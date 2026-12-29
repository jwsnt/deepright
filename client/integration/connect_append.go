package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"connect/connectsvc"
)

const defaultConnectAppendIntervalSeconds = 30

func selectConnectPendingRequestBatch(meta connectsvc.Meta, requests []connectsvc.Request, now time.Time) ([]connectsvc.Request, error) {
	source := strings.ToLower(strings.TrimSpace(firstNonEmpty(meta.Key, meta.Name)))
	if source == "feishu" {
		// Feishu has already collected split text and attachment events in its
		// local queue. Each Connect request is therefore a complete batch.
		if len(requests) == 0 {
			return nil, nil
		}
		return []connectsvc.Request{requests[0]}, nil
	}
	if source != "email" || len(requests) == 0 {
		return requests, nil
	}

	interval, err := integrationAppendInterval(source)
	if err != nil {
		return nil, err
	}
	type requestAt struct {
		request connectsvc.Request
		at      time.Time
	}
	ordered := make([]requestAt, 0, len(requests))
	for _, request := range requests {
		at, err := connectRequestReceivedAt(request)
		if err != nil {
			return nil, err
		}
		ordered = append(ordered, requestAt{request: request, at: at})
	}
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].at.Equal(ordered[j].at) {
			return ordered[i].request.ID < ordered[j].request.ID
		}
		return ordered[i].at.Before(ordered[j].at)
	})

	start := ordered[0].at
	cutoff := start.Add(interval)
	if now.Before(cutoff) {
		return nil, nil
	}
	selected := make([]connectsvc.Request, 0, len(ordered))
	for _, item := range ordered {
		if !item.at.Before(cutoff) {
			break
		}
		selected = append(selected, item.request)
	}
	return selected, nil
}

func integrationAppendInterval(source string) (time.Duration, error) {
	raw, _, err := readIntegrationStartupConfigRaw()
	if err != nil {
		return 0, fmt.Errorf("read config/config.json %s.append_interval: %w", source, err)
	}
	sectionValue, ok := raw[strings.ToLower(strings.TrimSpace(source))]
	if !ok {
		return time.Duration(defaultConnectAppendIntervalSeconds) * time.Second, nil
	}
	section, ok := sectionValue.(map[string]interface{})
	if !ok {
		return 0, fmt.Errorf("config/config.json %s must be an object", source)
	}
	value, ok := section["append_interval"]
	if !ok {
		return time.Duration(defaultConnectAppendIntervalSeconds) * time.Second, nil
	}
	var seconds int64
	switch typed := value.(type) {
	case json.Number:
		parsed, parseErr := typed.Int64()
		if parseErr != nil {
			return 0, fmt.Errorf("config/config.json %s.append_interval must be a positive integer number of seconds", source)
		}
		seconds = parsed
	case int:
		seconds = int64(typed)
	case int64:
		seconds = typed
	default:
		return 0, fmt.Errorf("config/config.json %s.append_interval must be a positive integer number of seconds", source)
	}
	if seconds <= 0 || seconds > int64((time.Duration(1<<63-1))/time.Second) {
		return 0, fmt.Errorf("config/config.json %s.append_interval must be a positive integer number of seconds", source)
	}
	return time.Duration(seconds) * time.Second, nil
}

func connectRequestReceivedAt(request connectsvc.Request) (time.Time, error) {
	for _, raw := range []string{request.RawRequest, request.Original} {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		var envelope struct {
			ReceivedAt string `json:"receivedAt"`
		}
		if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
			continue
		}
		if receivedAt := strings.TrimSpace(envelope.ReceivedAt); receivedAt != "" {
			parsed, err := time.Parse(time.RFC3339Nano, receivedAt)
			if err != nil {
				return time.Time{}, fmt.Errorf("parse request %d receivedAt: %w", request.ID, err)
			}
			return parsed, nil
		}
	}
	createdAt, err := connectsvc.RequestCreatedAt(request)
	if err != nil {
		return time.Time{}, fmt.Errorf("resolve request %d receive time: %w", request.ID, err)
	}
	return createdAt, nil
}

func requestsWithReceivedAt(requests []connectsvc.Request) ([]connectsvc.Request, error) {
	processed := append([]connectsvc.Request(nil), requests...)
	for index := range processed {
		at, err := connectRequestReceivedAt(processed[index])
		if err != nil {
			return nil, err
		}
		processed[index].CreatedAt = at.UTC().Format(time.RFC3339)
	}
	return processed, nil
}
