package ai.deepright.cli;

import java.nio.file.InvalidPathException;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Set;

/**
 * Heuristically detects recognized listing, search, and traversal commands that target a
 * filesystem root or mounted-volume root. It only understands the command forms parsed here;
 * it is not general shell analysis and is not a replacement for running commands in a sandbox.
 */
public final class CliGuard {
    private static final int MAX_NESTING = 8;

    private CliGuard() {
    }

    /**
     * Returns {@code true} when a recognized command form targets {@code /}, a mounted-volume
     * root, or a working directory that resolves to one of those roots. A {@code false} result
     * does not prove that an unrecognized command cannot access the filesystem root.
     */
    public static boolean isFullDiskScan(String command) {
        return isFullDiskScan(command, null);
    }

    public static boolean isFullDiskScan(String command, String workingDirectory) {
        if (command == null || command.isBlank()) {
            return false;
        }
        ParseResult parsed = tokenize(command);
        String currentDirectory = workingDirectory;
        for (List<Token> segment : parsed.commands) {
            if (isFullDiskScan(segment, 0, currentDirectory)) {
                return true;
            }
            currentDirectory = updateWorkingDirectory(segment, currentDirectory);
        }
        return false;
    }

    private static boolean isFullDiskScan(List<Token> tokens, int depth, String workingDirectory) {
        if (depth > MAX_NESTING) {
            return false;
        }
        List<String> words = withoutRedirections(tokens);
        int commandIndex = firstCommandIndex(words);
        if (commandIndex < 0) {
            return false;
        }

        String commandWord = words.get(commandIndex);
        String name = basename(commandWord).toLowerCase(Locale.ROOT);
        List<String> args = words.subList(commandIndex + 1, words.size());

        if (isShell(name)) {
            return inspectShellCommand(args, depth + 1, workingDirectory);
        }
        if (name.equals("eval") || name.equals("exec")) {
            return inspectWrappedCommand(args, depth + 1, workingDirectory);
        }

        if (name.equals("xargs")) {
            return inspectXargs(args, depth + 1, workingDirectory);
        }

        List<String> unwrapped = unwrapCommand(name, args);
        if (unwrapped != null) {
            return !unwrapped.isEmpty() && isFullDiskScan(toTokens(unwrapped), depth + 1, workingDirectory);
        }

        if (name.equals("find") || name.equals("gfind") || name.equals("bfs")) {
            List<String> paths = findPaths(args);
            return (paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                    : containsRootPath(paths, workingDirectory))
                    || findExecContainsScan(args, depth + 1, workingDirectory);
        }
        if (Set.of("rg", "ripgrep", "rga", "ag", "ack", "ugrep", "rgrep").contains(name)) {
            return recursiveSearchTargets(args, SearchKind.RIPGREP, workingDirectory);
        }
        if (name.equals("grep") || name.equals("egrep") || name.equals("fgrep")
                || name.equals("ggrep")) {
            if (!hasRecursiveFlag(args, true)) {
                return nonRecursiveSearchTouchesRoot(args, workingDirectory);
            }
            return recursiveSearchTargets(args, SearchKind.GREP, workingDirectory);
        }
        if (name.equals("fd") || name.equals("fdfind")) {
            return fdTargets(args, workingDirectory);
        }
        if (Set.of("tree", "broot", "ncdu", "dust", "dua", "fdupes", "jdupes", "rmlint", "fclones")
                .contains(name)) {
            if (name.equals("fclones")) {
                List<String> fcloneArgs = args.isEmpty() ? List.of() : args.subList(1, args.size());
                List<String> paths = positionalArguments(fcloneArgs);
                return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                        : containsRootPath(paths, workingDirectory);
            }
            List<String> paths = positionalArguments(args);
            return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                    : containsRootPath(paths, workingDirectory);
        }
        if (Set.of("eza", "exa", "lsd").contains(name)) {
            if (hasOption(args, "--tree") || hasShortFlag(args, 'T')) {
                List<String> paths = listingPaths(args);
                return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                        : containsRootPath(paths, workingDirectory);
            }
            List<String> paths = listingPaths(args);
            return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                    : containsRootPath(paths, workingDirectory);
        }
        if (name.equals("ls")) {
            List<String> paths = listingPaths(args);
            return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                    : containsRootPath(paths, workingDirectory);
        }
        if (name.equals("du") || name.equals("gdu")) {
            List<String> paths = positionalArguments(args);
            return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                    : containsRootPath(paths, workingDirectory);
        }
        if (name.equals("gzip") || name.equals("gunzip")) {
            if (hasRecursiveFlag(args, true)) {
                List<String> paths = positionalArguments(args);
                return containsRootPath(paths, workingDirectory);
            }
        }
        if (name.equals("cp") && hasCpRecursiveFlag(args)) {
            return sourceTargetsRoot(args, 1, workingDirectory);
        }
        if (name.equals("rsync")) {
            if (hasRsyncRecursiveFlag(args)) {
                return sourceTargetsRoot(args, 1, workingDirectory);
            }
        }
        if (name.equals("ditto")) {
            return sourceTargetsRoot(args, 1, workingDirectory);
        }
        if (name.equals("tar") && isTarCreate(args)) {
            return tarCreatesFromRoot(args, workingDirectory);
        }
        if (name.equals("zip") && hasRecursiveFlag(args, true)) {
            List<String> paths = positionalArguments(args);
            return paths.size() > 1 && containsRootPath(paths.subList(1, paths.size()), workingDirectory);
        }

        return false;
    }

    private static boolean inspectShellCommand(List<String> args, int depth, String workingDirectory) {
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("-c") || (arg.startsWith("-") && !arg.startsWith("--") && arg.substring(1).contains("c"))) {
                if (i + 1 >= args.size()) {
                    return false;
                }
                String script = args.get(i + 1);
                ParseResult parsed = tokenize(script);
                String currentDirectory = workingDirectory;
                for (List<Token> nested : parsed.commands) {
                    if (isFullDiskScan(nested, depth + 1, currentDirectory)) {
                        return true;
                    }
                    currentDirectory = updateWorkingDirectory(nested, currentDirectory);
                }
                return false;
            }
        }
        return false;
    }

    private static boolean inspectWrappedCommand(List<String> args, int depth, String workingDirectory) {
        return !args.isEmpty() && isFullDiskScan(toTokens(args), depth + 1, workingDirectory);
    }

    private static boolean inspectXargs(List<String> args, int depth, String workingDirectory) {
        List<String> command = unwrapCommand("xargs", args);
        if (command == null || command.isEmpty()) {
            return false;
        }
        return isFullDiskScan(toTokens(command), depth + 1, workingDirectory);
    }

    private static String updateWorkingDirectory(List<Token> tokens, String workingDirectory) {
        List<String> words = withoutRedirections(tokens);
        int commandIndex = firstCommandIndex(words);
        if (commandIndex < 0 || !basename(words.get(commandIndex)).equalsIgnoreCase("cd")) {
            return workingDirectory;
        }
        int pathIndex = commandIndex + 1;
        if (pathIndex < words.size() && words.get(pathIndex).equals("--")) {
            pathIndex++;
        }
        if (pathIndex >= words.size() || containsShellExpansion(words.get(pathIndex))) {
            return workingDirectory;
        }
        try {
            Path target = Paths.get(words.get(pathIndex).replace('\\', '/'));
            if (!target.isAbsolute()) {
                if (workingDirectory == null || workingDirectory.isBlank()) {
                    return workingDirectory;
                }
                target = Paths.get(workingDirectory).resolve(target);
            }
            return target.normalize().toString();
        } catch (InvalidPathException ignored) {
            return workingDirectory;
        }
    }

    /** Returns null when the command is not one of the recognized transparent wrappers. */
    private static List<String> unwrapCommand(String name, List<String> args) {
        int i = 0;
        switch (name) {
            case "sudo", "doas" -> {
                while (i < args.size() && args.get(i).startsWith("-")) {
                    String option = args.get(i++);
                    if (Set.of("-u", "--user", "-g", "--group", "-h", "--host", "-p", "--prompt",
                            "-C", "-D", "--chdir", "-R", "--chroot", "-T", "--command-timeout").contains(option)
                            && i < args.size()) {
                        i++;
                    }
                }
            }
            case "env" -> {
                while (i < args.size()) {
                    String arg = args.get(i);
                    if (arg.equals("--")) {
                        i++;
                        break;
                    }
                    if (arg.equals("-S") || arg.equals("--split-string")) {
                        return List.of("$opaque-env-split");
                    }
                    if (arg.equals("-i") || arg.equals("--ignore-environment") || arg.equals("-0")) {
                        i++;
                    } else if (arg.equals("-u") || arg.equals("--unset")) {
                        i = Math.min(args.size(), i + 2);
                    } else if (arg.startsWith("-")) {
                        i++;
                    } else if (isAssignment(arg)) {
                        i++;
                    } else {
                        break;
                    }
                }
            }
            case "nice" -> {
                if (i < args.size() && args.get(i).equals("-n")) {
                    i = Math.min(args.size(), i + 2);
                } else if (i < args.size() && args.get(i).startsWith("-n")) {
                    i++;
                }
            }
            case "timeout" -> {
                while (i < args.size() && args.get(i).startsWith("-")) {
                    String option = args.get(i++);
                    if ((option.equals("-k") || option.equals("--kill-after")) && i < args.size()) {
                        i++;
                    }
                }
                if (i < args.size()) {
                    i++; // duration
                }
            }
            case "nohup", "time", "stdbuf", "chronic", "watch" -> {
                while (i < args.size() && args.get(i).startsWith("-") && !args.get(i).equals("--")) {
                    i++;
                }
                if (i < args.size() && args.get(i).equals("--")) {
                    i++;
                }
            }
            case "command" -> {
                while (i < args.size() && (args.get(i).equals("-p") || args.get(i).equals("-v")
                        || args.get(i).equals("-V") || args.get(i).equals("--"))) {
                    if (args.get(i).equals("-v") || args.get(i).equals("-V")) {
                        return List.of();
                    }
                    if (args.get(i).equals("--")) {
                        i++;
                        break;
                    }
                    i++;
                }
            }
            case "busybox" -> {
                if (i < args.size() && args.get(i).startsWith("-")) {
                    return List.of("busybox");
                }
            }
            case "xargs" -> {
                while (i < args.size() && args.get(i).startsWith("-")) {
                    String option = args.get(i++);
                    if (Set.of("-E", "-I", "-J", "-L", "-n", "-P", "-s", "-a", "-d", "--arg-file",
                            "--delimiter", "--eof", "--max-args", "--max-chars", "--max-lines", "--replace",
                            "--max-procs").contains(option)
                            && i < args.size()) {
                        i++;
                    }
                }
                if (i >= args.size()) {
                    return List.of(); // xargs' default command is echo
                }
            }
            default -> {
                return null;
            }
        }

        if (name.equals("busybox") && i < args.size()) {
            i++; // applet name
        }
        if (i >= args.size()) {
            return List.of();
        }
        return args.subList(i, args.size());
    }

    private static boolean isShell(String name) {
        return Set.of("sh", "bash", "zsh", "dash", "ksh").contains(name);
    }

    private static List<String> findPaths(List<String> args) {
        List<String> paths = new ArrayList<>();
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("-H") || arg.equals("-L") || arg.equals("-P")) {
                continue;
            }
            if (arg.equals("!") || arg.equals("(") || arg.equals(")")
                    || (arg.startsWith("-") && !arg.matches("-[0-9]+"))) {
                break;
            }
            paths.add(arg);
        }
        return paths;
    }

    private static boolean findExecContainsScan(List<String> args, int depth, String workingDirectory) {
        for (int i = 0; i < args.size(); i++) {
            if (!Set.of("-exec", "-execdir", "-ok", "-okdir").contains(args.get(i))) {
                continue;
            }
            int end = i + 1;
            while (end < args.size() && !args.get(end).equals(";") && !args.get(end).equals("+")) {
                end++;
            }
            if (end > i + 1 && isFullDiskScan(toTokens(args.subList(i + 1, end)), depth + 1, workingDirectory)) {
                return true;
            }
            i = end;
        }
        return false;
    }

    private enum SearchKind { GREP, RIPGREP }

    private static boolean recursiveSearchTargets(List<String> args, SearchKind kind, String workingDirectory) {
        List<String> positionals = new ArrayList<>();
        boolean afterDoubleDash = false;
        boolean patternProvided = false;
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("--")) {
                afterDoubleDash = true;
                continue;
            }
            if (!afterDoubleDash && arg.startsWith("-")) {
                if (arg.equals("-e") || arg.equals("--regexp") || arg.equals("-f") || arg.equals("--file")) {
                    patternProvided = true;
                }
                if (Set.of("-e", "--regexp", "-f", "--file", "-m", "--max-count", "-A", "-B", "-C",
                        "--context", "--before-context", "--after-context", "--include", "--exclude",
                        "--exclude-dir", "--exclude-from", "--directories", "-d", "--max-depth", "--glob", "-g", "-t", "-j",
                        "--threads", "--type", "--type-add", "--type-clear").contains(arg)
                        && i + 1 < args.size()) {
                    i++;
                }
                if (arg.startsWith("--regexp=") || arg.startsWith("--file=")) {
                    patternProvided = true;
                }
                continue;
            }
            positionals.add(arg);
        }
        if (kind == SearchKind.RIPGREP && hasOption(args, "--files")) {
            return positionals.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                    : containsRootPath(positionals, workingDirectory);
        }
        // grep/rg take a pattern first; subsequent positional arguments are paths. With no
        // explicit path these tools search their current directory in recursive mode.
        int pathStart = patternProvided ? 0 : 1;
        List<String> paths = positionals.size() <= pathStart ? List.of() : positionals.subList(pathStart, positionals.size());
        return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                : containsRootPath(paths, workingDirectory);
    }

    private static boolean nonRecursiveSearchTouchesRoot(List<String> args, String workingDirectory) {
        List<String> positionals = new ArrayList<>();
        boolean patternProvided = false;
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("--")) {
                positionals.addAll(args.subList(i + 1, args.size()));
                break;
            }
            if (arg.equals("-e") || arg.equals("--regexp")) {
                patternProvided = true;
                i++;
            } else if (arg.startsWith("--regexp=")) {
                patternProvided = true;
            } else if (arg.startsWith("-")) {
                continue;
            } else {
                positionals.add(arg);
            }
        }
        int pathStart = patternProvided ? 0 : 1;
        return positionals.size() > pathStart
                && containsRootPath(positionals.subList(pathStart, positionals.size()), workingDirectory);
    }

    private static boolean fdTargets(List<String> args, String workingDirectory) {
        List<String> positionals = positionalArguments(args);
        List<String> paths = positionals.size() < 2 ? List.of() : positionals.subList(1, positionals.size());
        return paths.isEmpty() ? isWorkingDirectoryRoot(workingDirectory)
                : containsRootPath(paths, workingDirectory);
    }

    private static boolean hasRecursiveFlag(List<String> args, boolean shortFlag) {
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("--recursive") || arg.equals("--dereference-recursive")) {
                return true;
            }
            if (shortFlag && arg.equals("-d") && i + 1 < args.size()
                    && args.get(i + 1).equalsIgnoreCase("recurse")) {
                return true;
            }
            if (shortFlag && arg.startsWith("-") && !arg.startsWith("--")
                    && (arg.indexOf('R') >= 0 || arg.indexOf('r') >= 0)) {
                return true;
            }
            if (!shortFlag && (arg.equals("-r") || arg.equals("-R") || arg.equals("--directories=recurse")
                    || arg.equals("--recursive"))) {
                return true;
            }
        }
        return false;
    }

    private static boolean hasRsyncRecursiveFlag(List<String> args) {
        for (String arg : args) {
            if (arg.equals("--recursive") || arg.equals("--archive") || arg.equals("-a")
                    || arg.startsWith("--recursive=") || (arg.startsWith("-") && !arg.startsWith("--")
                    && (arg.indexOf('r') >= 0 || arg.indexOf('a') >= 0))) {
                return true;
            }
        }
        return false;
    }

    private static boolean hasCpRecursiveFlag(List<String> args) {
        return hasRecursiveFlag(args, true) || args.stream().anyMatch(arg -> arg.equals("--archive")
                || arg.equals("-a") || (arg.startsWith("-") && !arg.startsWith("--") && arg.indexOf('a') >= 0));
    }

    private static boolean isTarCreate(List<String> args) {
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("--create") || arg.equals("-c")
                    || (arg.startsWith("-") && !arg.startsWith("--") && arg.substring(1).contains("c"))
                    || (i == 0 && arg.matches("[A-Za-z]*c[A-Za-z]*"))) {
                return true;
            }
        }
        return false;
    }

    private static boolean tarCreatesFromRoot(List<String> args, String workingDirectory) {
        List<String> sourcePaths = new ArrayList<>();
        String currentDirectory = workingDirectory;
        boolean skipArchivePath = false;
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (skipArchivePath) {
                skipArchivePath = false;
                continue;
            }
            if (arg.equals("-C") || arg.equals("--directory")) {
                if (i + 1 < args.size()) {
                    String directory = args.get(++i);
                    currentDirectory = resolvePath(directory, currentDirectory);
                }
                continue;
            }
            if (arg.startsWith("--directory=")) {
                currentDirectory = resolvePath(arg.substring("--directory=".length()), currentDirectory);
                continue;
            }
            if (arg.equals("-f") || arg.equals("--file")) {
                skipArchivePath = true;
                continue;
            }
            if (arg.startsWith("--file=")) {
                continue;
            }
            if (arg.startsWith("-") && !arg.startsWith("--") && arg.substring(1).contains("f")) {
                skipArchivePath = true;
                continue;
            }
            if (i == 0 && arg.matches("[A-Za-z]*f[A-Za-z]*")) {
                skipArchivePath = true;
                continue;
            }
            if (arg.startsWith("-") || (i == 0 && arg.matches("[A-Za-z]*c[A-Za-z]*"))) {
                continue;
            }
            sourcePaths.add(arg);
        }
        return containsRootPath(sourcePaths, currentDirectory);
    }

    private static String resolvePath(String path, String workingDirectory) {
        try {
            Path target = Paths.get(path.replace('\\', '/'));
            if (!target.isAbsolute()) {
                if (workingDirectory == null || workingDirectory.isBlank()) {
                    return workingDirectory;
                }
                target = Paths.get(workingDirectory).resolve(target);
            }
            return target.normalize().toString();
        } catch (InvalidPathException ignored) {
            return workingDirectory;
        }
    }

    private static List<String> positionalArguments(List<String> args) {
        List<String> result = new ArrayList<>();
        boolean endOptions = false;
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("--")) {
                endOptions = true;
                continue;
            }
            if (!endOptions && arg.startsWith("-")) {
                if (Set.of("-d", "--max-depth", "--depth", "-w", "--width", "-I", "--ignore", "-L", "--level",
                        "-f", "--file", "-o", "--output", "-t", "--time-style").contains(arg)
                        && i + 1 < args.size()) {
                    i++;
                }
                continue;
            }
            result.add(arg);
        }
        return result;
    }

    private static List<String> listingPaths(List<String> args) {
        List<String> paths = new ArrayList<>();
        boolean afterDoubleDash = false;
        for (int i = 0; i < args.size(); i++) {
            String arg = args.get(i);
            if (arg.equals("--")) {
                afterDoubleDash = true;
                continue;
            }
            if (!afterDoubleDash && arg.startsWith("-")) {
                if (Set.of("-I", "--ignore", "-w", "--width", "--time-style").contains(arg)
                        && i + 1 < args.size()) {
                    i++;
                }
                continue;
            }
            paths.add(arg);
        }
        return paths;
    }

    private static boolean containsRootPath(List<String> paths, String workingDirectory) {
        for (String path : paths) {
            if (isRootTarget(path, workingDirectory)) {
                return true;
            }
        }
        return false;
    }

    private static boolean sourceTargetsRoot(List<String> args, int destinationCount, String workingDirectory) {
        List<String> positional = positionalArguments(args);
        if (positional.size() <= destinationCount) {
            return false;
        }
        return containsRootPath(positional.subList(0, positional.size() - destinationCount), workingDirectory);
    }

    private static boolean isWorkingDirectoryRoot(String workingDirectory) {
        return isRootTarget(".", workingDirectory);
    }

    private static boolean isRootTarget(String path, String workingDirectory) {
        if (path == null || path.isBlank() || path.contains("://")) {
            return false;
        }
        if (isRootPathOrGlob(path)) {
            return true;
        }
        try {
            Path target = Paths.get(path.replace('\\', '/'));
            if (!target.isAbsolute()) {
                if (workingDirectory == null || workingDirectory.isBlank()) {
                    return false;
                }
                target = Paths.get(workingDirectory).resolve(target);
            }
            return isRootPathOrGlob(target.normalize().toString());
        } catch (InvalidPathException ignored) {
            return false;
        }
    }

    private static boolean isRootPathOrGlob(String value) {
        if (value == null || value.isBlank() || containsShellExpansion(value)) {
            return false;
        }
        String pathText = value.replace('\\', '/');
        if (!pathText.startsWith("/")) {
            return false;
        }
        String firstComponent = pathText.length() > 1 ? pathText.substring(1).split("/", 2)[0] : "";
        if (firstComponent.isEmpty() || hasShellGlob(firstComponent)
                || (hasShellGlob(pathText) && hasParentPathComponent(pathText))
                || hasMountedVolumeGlob(pathText, "/Volumes")
                || hasMountedVolumeGlob(pathText, "/System/Volumes")) {
            return true;
        }
        try {
            Path normalized = Paths.get(pathText).normalize();
            String absolute = normalized.toString();
            if (absolute.isEmpty() || absolute.equals("/")) {
                return true;
            }
            if (absolute.equals("/Volumes") || isMountedVolumeRoot("/Volumes", absolute)
                    || absolute.equals("/System/Volumes") || isMountedVolumeRoot("/System/Volumes", absolute)) {
                return true; // macOS mount roots and the APFS system/data volume roots.
            }
            return false;
        } catch (InvalidPathException ignored) {
            return true;
        }
    }

    private static boolean isMountedVolumeRoot(String parentPath, String absolutePath) {
        String volumePrefix = parentPath + "/";
        if (!absolutePath.startsWith(volumePrefix)) {
            return false;
        }
        return absolutePath.substring(volumePrefix.length()).indexOf('/') < 0;
    }

    private static boolean hasMountedVolumeGlob(String path, String parentPath) {
        String prefix = parentPath + "/";
        if (!path.startsWith(prefix)) {
            return false;
        }
        String firstChild = path.substring(prefix.length()).split("/", 2)[0];
        return hasShellGlob(firstChild);
    }

    private static boolean hasShellGlob(String value) {
        return value.chars().anyMatch(c -> "*?[]{}()|^".indexOf(c) >= 0);
    }

    private static boolean hasParentPathComponent(String path) {
        for (String component : path.split("/")) {
            if (component.equals("..")) {
                return true;
            }
        }
        return false;
    }

    private static boolean hasOption(List<String> args, String option) {
        return args.stream().anyMatch(arg -> arg.equals(option) || arg.startsWith(option + "="));
    }

    private static boolean hasShortFlag(List<String> args, char flag) {
        return args.stream().anyMatch(arg -> arg.startsWith("-") && !arg.startsWith("--")
                && arg.indexOf(flag) >= 0);
    }

    private static int firstCommandIndex(List<String> words) {
        int i = 0;
        while (i < words.size() && isAssignment(words.get(i))) {
            i++;
        }
        return i < words.size() ? i : -1;
    }

    private static boolean isAssignment(String value) {
        return value.matches("[A-Za-z_][A-Za-z0-9_]*=.*");
    }

    private static String basename(String command) {
        int slash = command.lastIndexOf('/');
        return slash >= 0 ? command.substring(slash + 1) : command;
    }

    private static boolean containsShellExpansion(String value) {
        return value.indexOf('$') >= 0 || value.indexOf('`') >= 0;
    }

    private static List<Token> toTokens(List<String> words) {
        List<Token> result = new ArrayList<>();
        for (String word : words) {
            result.add(new Token(word, TokenKind.WORD));
        }
        return result;
    }

    private static List<String> withoutRedirections(List<Token> tokens) {
        List<String> words = new ArrayList<>();
        boolean skipTarget = false;
        for (int i = 0; i < tokens.size(); i++) {
            Token token = tokens.get(i);
            if (token.kind == TokenKind.REDIRECT) {
                if (!words.isEmpty() && words.get(words.size() - 1).matches("[0-9]+")) {
                    words.remove(words.size() - 1);
                }
                skipTarget = true;
                continue;
            }
            if (skipTarget) {
                skipTarget = false;
                continue;
            }
            if (token.kind == TokenKind.WORD) {
                words.add(token.value);
            }
        }
        return words;
    }

    private static ParseResult tokenize(String input) {
        HereDocResult hereDoc = stripHereDocBodies(input);
        input = hereDoc.command;
        List<List<Token>> commands = new ArrayList<>();
        List<Token> current = new ArrayList<>();
        StringBuilder word = new StringBuilder();
        char quote = 0;
        boolean escaped = false;
        boolean malformed = hereDoc.malformed;
        boolean hasBacktick = false;
        boolean redirectNext = false;

        for (int i = 0; i < input.length(); i++) {
            char c = input.charAt(i);
            if (escaped) {
                escaped = false;
                if (c != '\n') {
                    word.append(c);
                }
                continue;
            }
            if (quote != 0) {
                if (c == quote) {
                    quote = 0;
                } else if (c == '\\' && quote == '"' && i + 1 < input.length()) {
                    escaped = true;
                } else {
                    if (c == '`') {
                        hasBacktick = true;
                    }
                    word.append(c);
                }
                continue;
            }
            if (c == '\\') {
                escaped = true;
            } else if (c == '\'' || c == '"') {
                quote = c;
            } else if (c == '`') {
                hasBacktick = true;
                word.append(c);
            } else if (c == '<' || c == '>') {
                flushWord(word, current, redirectNext);
                redirectNext = false;
                current.add(new Token(String.valueOf(c), TokenKind.REDIRECT));
                redirectNext = true;
            } else if (Character.isWhitespace(c)) {
                boolean hadWord = word.length() > 0;
                flushWord(word, current, redirectNext);
                if (hadWord) {
                    redirectNext = false;
                }
                if (c == '\n') {
                    if (redirectNext) {
                        malformed = true;
                        redirectNext = false;
                    }
                    commands.add(current);
                    current = new ArrayList<>();
                }
            } else if (";|&()".indexOf(c) >= 0) {
                flushWord(word, current, redirectNext);
                redirectNext = false;
                commands.add(current);
                current = new ArrayList<>();
            } else {
                word.append(c);
            }
        }
        boolean hadFinalWord = word.length() > 0;
        flushWord(word, current, redirectNext);
        if (hadFinalWord) {
            redirectNext = false;
        }
        if (quote != 0 || escaped || redirectNext) {
            malformed = true;
        }
        commands.add(current);
        return new ParseResult(commands, malformed, hasBacktick);
    }

    private static HereDocResult stripHereDocBodies(String command) {
        String[] lines = command.split("\\n", -1);
        StringBuilder result = new StringBuilder(command.length());
        for (int i = 0; i < lines.length; i++) {
            String line = lines[i];
            result.append(line).append('\n');
            List<HereDoc> hereDocs = findHereDocs(line);
            for (HereDoc hereDoc : hereDocs) {
                boolean terminatorFound = false;
                while (++i < lines.length) {
                    String candidate = lines[i];
                    String compared = hereDoc.stripTabs ? candidate.replaceFirst("^\\t+", "") : candidate;
                    if (compared.equals(hereDoc.delimiter)) {
                        terminatorFound = true;
                        break;
                    }
                }
                if (!terminatorFound) {
                    return new HereDocResult(command, true);
                }
                result.append('\n'); // Preserve the command boundary, discard literal input data.
            }
        }
        return new HereDocResult(result.toString(), false);
    }

    private static List<HereDoc> findHereDocs(String line) {
        List<HereDoc> result = new ArrayList<>();
        char quote = 0;
        boolean escaped = false;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (escaped) {
                escaped = false;
                continue;
            }
            if (quote != 0) {
                if (c == quote) {
                    quote = 0;
                } else if (c == '\\' && quote == '"') {
                    escaped = true;
                }
                continue;
            }
            if (c == '\\') {
                escaped = true;
            } else if (c == '\'' || c == '"') {
                quote = c;
            } else if (c == '<' && i + 1 < line.length() && line.charAt(i + 1) == '<'
                    && (i + 2 >= line.length() || line.charAt(i + 2) != '<')) {
                int cursor = i + 2;
                boolean stripTabs = cursor < line.length() && line.charAt(cursor) == '-';
                if (stripTabs) {
                    cursor++;
                }
                while (cursor < line.length() && Character.isWhitespace(line.charAt(cursor))) {
                    cursor++;
                }
                if (cursor >= line.length()) {
                    continue;
                }
                StringBuilder delimiter = new StringBuilder();
                char delimiterQuote = 0;
                if (line.charAt(cursor) == '\'' || line.charAt(cursor) == '"') {
                    delimiterQuote = line.charAt(cursor++);
                }
                while (cursor < line.length()) {
                    char part = line.charAt(cursor);
                    if (delimiterQuote != 0) {
                        if (part == delimiterQuote) {
                            cursor++;
                            break;
                        }
                        delimiter.append(part);
                    } else if (Character.isWhitespace(part) || ";|&<>".indexOf(part) >= 0) {
                        break;
                    } else if (part == '\\' && cursor + 1 < line.length()) {
                        delimiter.append(line.charAt(++cursor));
                    } else {
                        delimiter.append(part);
                    }
                    cursor++;
                }
                if (!delimiter.isEmpty()) {
                    result.add(new HereDoc(delimiter.toString(), stripTabs));
                }
                i = cursor - 1;
            }
        }
        return result;
    }

    private static void flushWord(StringBuilder word, List<Token> tokens, boolean redirectTarget) {
        if (word.length() > 0) {
            tokens.add(new Token(word.toString(), redirectTarget ? TokenKind.REDIRECT_TARGET : TokenKind.WORD));
            word.setLength(0);
        }
    }

    private enum TokenKind { WORD, REDIRECT, REDIRECT_TARGET }

    private record Token(String value, TokenKind kind) {
    }

    private record ParseResult(List<List<Token>> commands, boolean malformed, boolean hasBacktick) {
    }

    private record HereDoc(String delimiter, boolean stripTabs) {
    }

    private record HereDocResult(String command, boolean malformed) {
    }
}
