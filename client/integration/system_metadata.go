package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"agent-scanner/agentcore"
)

const integrationSystemProbeTimeout = 4 * time.Second

type integrationSystemInfo struct {
	language string
	region   string
	brand    string
	model    string
	timezone string
}

var (
	integrationSystemInfoOnce  sync.Once
	integrationSystemInfoValue integrationSystemInfo
	macModelIdentifierPattern  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*[0-9]+,[0-9]+$`)
)

func detectedIntegrationSystemInfo() integrationSystemInfo {
	integrationSystemInfoOnce.Do(func() {
		integrationSystemInfoValue = detectIntegrationSystemInfo()
	})
	return integrationSystemInfoValue
}

// injectIntegrationSystemMetadata replaces caller-supplied system fields with
// the effective environment values for this Integration process and omits
// fields that have neither a detected nor a user-defined value.
func injectIntegrationSystemMetadata(metaMap map[string]interface{}) {
	if metaMap == nil {
		return
	}
	for _, key := range []string{"language", "region", "brand", "model", "timezone"} {
		delete(metaMap, key)
	}
	info := effectiveIntegrationSystemInfo()
	for key, value := range map[string]string{
		"language": info.language,
		"region":   info.region,
		"brand":    info.brand,
		"model":    info.model,
	} {
		if value != "" {
			metaMap[key] = value
		}
	}
	if info.timezone != "" {
		metaMap["timezone"] = info.timezone
	}
}

func detectIntegrationSystemInfo() integrationSystemInfo {
	info := integrationSystemInfo{brand: integrationSystemBrand(runtime.GOOS), timezone: agentcore.DetectSystemTimezone()}
	switch runtime.GOOS {
	case "darwin":
		info.language, info.region = detectMacSystemLocale()
		info.model = detectMacSystemModel()
	case "windows":
		windowsInfo := detectWindowsSystemInfo()
		info.language = windowsInfo.Language
		info.region = windowsInfo.Region
		info.model = windowsInfo.Model
	case "linux":
		info.language, info.region = detectLinuxSystemLocale()
		info.model = detectLinuxSystemModel()
	}
	if info.language == "" {
		info.language = detectEnvironmentSystemLanguage()
	}
	if info.region == "" {
		info.region = detectEnvironmentSystemRegion()
	}
	info.language = normalizeSystemLocale(info.language)
	info.region = normalizeSystemRegion(info.region)
	info.model = normalizeSystemValue(info.model)
	info.timezone = strings.TrimSpace(info.timezone)
	return info
}

func integrationSystemBrand(goos string) string {
	switch goos {
	case "windows":
		return "windows"
	case "darwin":
		return "mac"
	case "linux":
		return "linux"
	default:
		return ""
	}
}

func detectMacSystemLocale() (string, string) {
	languages := parseMacSystemLanguages(runIntegrationSystemCommand("defaults", "read", "-g", "AppleLanguages"))
	regionLocale := runIntegrationSystemCommand("defaults", "read", "-g", "AppleLocale")
	language := ""
	if len(languages) > 0 {
		language = languages[0]
	}
	if language == "" {
		language = regionLocale
	}
	region := systemRegionFromLocale(regionLocale)
	if region == "" {
		region = systemRegionFromLocale(language)
	}
	return language, region
}

func parseMacSystemLanguages(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	raw = strings.NewReplacer("(", "", ")", "", "\n", ",").Replace(raw)
	parts := strings.Split(raw, ",")
	languages := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(strings.Trim(part, `"' ;`))
		if language := normalizeSystemLocale(part); language != "" {
			languages = append(languages, language)
		}
	}
	return languages
}

func detectMacSystemModel() string {
	var result map[string][]map[string]any
	if output := runIntegrationSystemCommand("system_profiler", "-json", "SPHardwareDataType"); json.Unmarshal([]byte(output), &result) == nil {
		if hardware := result["SPHardwareDataType"]; len(hardware) > 0 {
			model := integrationStringValue(hardware[0], "machine_model", "model_name", "model")
			name := integrationStringValue(hardware[0], "machine_name", "_name", "name")
			if model != "" {
				if name != "" && !strings.EqualFold(name, model) && macModelIdentifierPattern.MatchString(model) {
					return name + " (" + model + ")"
				}
				return model
			}
			if name != "" {
				return name
			}
		}
	}
	model := runIntegrationSystemCommand("sysctl", "-n", "hw.model")
	if model == "" {
		return ""
	}
	return model
}

func integrationStringValue(values map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := values[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

type windowsSystemInfo struct {
	Language string `json:"language"`
	Region   string `json:"region"`
	Model    string `json:"model"`
}

func detectWindowsSystemInfo() windowsSystemInfo {
	const script = `
$ErrorActionPreference = 'SilentlyContinue'
$ProgressPreference = 'SilentlyContinue'
$language = ''
$region = ''
$model = ''
try {
  $languages = Get-WinUserLanguageList
  if ($languages.Count -gt 0) { $language = $languages[0].LanguageTag }
} catch { }
if (-not $language) { $language = [Globalization.CultureInfo]::CurrentUICulture.Name }
try {
  $geoId = (Get-WinHomeLocation).GeoId
  if ($geoId) {
    $candidate = [Globalization.CultureInfo]::GetCultures([Globalization.CultureTypes]::SpecificCultures) |
      ForEach-Object { try { [Globalization.RegionInfo]::new($_.Name) } catch { } } |
      Where-Object { $_ -and $_.GeoId -eq $geoId } |
      Select-Object -First 1
    if ($candidate) { $region = $candidate.TwoLetterISORegionName }
  }
} catch { }
if (-not $region) {
  try { $region = [Globalization.RegionInfo]::CurrentRegion.TwoLetterISORegionName } catch { }
}
try {
  $model = (Get-CimInstance -ClassName Win32_ComputerSystem -ErrorAction Stop).Model
} catch {
  try { $model = (Get-WmiObject -Class Win32_ComputerSystem -ErrorAction Stop).Model } catch { }
}
[pscustomobject]@{ language = $language; region = $region; model = $model } | ConvertTo-Json -Compress
`
	powershell := "powershell.exe"
	if _, err := exec.LookPath(powershell); err != nil {
		powershell = "pwsh.exe"
	}
	output := runIntegrationSystemCommand(powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	var info windowsSystemInfo
	_ = json.Unmarshal([]byte(output), &info)
	return info
}

func detectLinuxSystemLocale() (string, string) {
	settings := readLinuxSystemLocaleSettings()
	language := firstSystemLocale(
		firstSystemLanguage(os.Getenv("LANGUAGE")),
		os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"),
		settings["LANGUAGE"], settings["LC_ALL"], settings["LC_MESSAGES"], settings["LANG"], settings["LC_CTYPE"],
	)
	region := firstSystemLocale(
		os.Getenv("LC_ALL"), os.Getenv("LC_MONETARY"), os.Getenv("LC_TIME"), os.Getenv("LANG"),
		settings["LC_ALL"], settings["LC_MONETARY"], settings["LC_TIME"], settings["LANG"], settings["LC_CTYPE"],
	)
	return language, systemRegionFromLocale(region)
}

func firstSystemLanguage(raw string) string {
	for _, item := range strings.Split(raw, ":") {
		if normalized := normalizeSystemLocale(item); normalized != "" {
			return normalized
		}
	}
	return ""
}

func firstSystemLocale(values ...string) string {
	for _, value := range values {
		if normalized := normalizeSystemLocale(value); normalized != "" {
			return normalized
		}
	}
	return ""
}

func readLinuxSystemLocaleSettings() map[string]string {
	settings := make(map[string]string)
	for _, path := range []string{"/etc/locale.conf", "/etc/default/locale"} {
		file, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			if key != "LANG" && key != "LANGUAGE" && !strings.HasPrefix(key, "LC_") {
				continue
			}
			value = strings.TrimSpace(value)
			if unquoted, err := strconv.Unquote(value); err == nil {
				value = unquoted
			} else {
				value = strings.Trim(value, `"'`)
			}
			if value != "" {
				settings[key] = value
			}
		}
		_ = file.Close()
	}
	return settings
}

func detectLinuxSystemModel() string {
	for _, path := range []string{
		"/sys/class/dmi/id/product_name",
		"/sys/firmware/devicetree/base/model",
	} {
		data, err := os.ReadFile(path)
		if err == nil {
			if model := normalizeSystemValue(strings.TrimRight(string(data), "\x00\n\r ")); model != "" {
				return model
			}
		}
	}
	return ""
}

func detectEnvironmentSystemLanguage() string {
	if runtime.GOOS == "linux" {
		if language := firstSystemLanguage(os.Getenv("LANGUAGE")); language != "" {
			return language
		}
	}
	return firstSystemLocale(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"), os.Getenv("LC_CTYPE"))
}

func detectEnvironmentSystemRegion() string {
	return systemRegionFromLocale(firstSystemLocale(
		os.Getenv("LC_ALL"), os.Getenv("LC_MONETARY"), os.Getenv("LC_TIME"), os.Getenv("LANG"), os.Getenv("LC_CTYPE"),
	))
}

func normalizeSystemLocale(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if index := strings.IndexAny(value, ".@"); index >= 0 {
		value = value[:index]
	}
	value = strings.ReplaceAll(value, "_", "-")
	value = strings.Trim(value, `"' `)
	if strings.EqualFold(value, "c") || strings.EqualFold(value, "posix") {
		return ""
	}
	parts := strings.Split(value, "-")
	for index, part := range parts {
		if part == "" {
			continue
		}
		switch {
		case index == 0:
			parts[index] = strings.ToLower(part)
		case len(part) == 2 && isSystemAlpha(part):
			parts[index] = strings.ToUpper(part)
		case len(part) == 4 && isSystemAlpha(part):
			parts[index] = strings.ToUpper(part[:1]) + strings.ToLower(part[1:])
		}
	}
	return strings.Join(parts, "-")
}

func systemRegionFromLocale(locale string) string {
	parts := strings.Split(normalizeSystemLocale(locale), "-")
	for _, part := range parts[1:] {
		if len(part) == 2 && isSystemAlpha(part) {
			return strings.ToUpper(part)
		}
	}
	return ""
}

func normalizeSystemRegion(value string) string {
	value = strings.TrimSpace(value)
	if len(value) == 2 && isSystemAlpha(value) {
		return strings.ToUpper(value)
	}
	return systemRegionFromLocale(value)
}

func isSystemAlpha(value string) bool {
	for _, char := range value {
		if (char < 'A' || char > 'Z') && (char < 'a' || char > 'z') {
			return false
		}
	}
	return value != ""
}

func normalizeSystemValue(value string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
}

func runIntegrationSystemCommand(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), integrationSystemProbeTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(output))
}
