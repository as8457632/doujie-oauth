package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

var videoRetrievePollDelay = 5 * time.Second
var videoRetrievePollAttempts = 180

func retrieveOnlyConversationID(payload []byte) string {
	var root struct {
		RetrieveOnly  bool   `json:"retrieve_only"`
		ConversationID string `json:"conversation_id"`
	}
	_ = json.Unmarshal(payload, &root)
	if !root.RetrieveOnly {
		return ""
	}
	return strings.TrimSpace(root.ConversationID)
}

func latestConversationVideo(c credential, conversationID string, sender httpSender) (*generatedVideo, error) {
	resp, err := doVideoJSONRequest(c, "/alice/conversation/latest_messagelist", mustJSON(map[string]any{
		"request_list": []any{map[string]any{
			"conversation_id": conversationID,
			"message_index":   0,
			"count":           20,
		}},
	}), sender)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Data    struct {
			MessageMap map[string][]map[string]any `json:"message_map"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &payload) != nil {
		return nil, pluginabi.NewError("upstream_error", "Doubao conversation messages were invalid", http.StatusBadGateway)
	}
	if payload.Code != 0 {
		return nil, pluginabi.NewError("upstream_rejected", sanitizeUpstream(firstNonEmpty(payload.Message, payload.Msg, "conversation messages unavailable")), http.StatusBadGateway)
	}
	var messages []map[string]any
	for _, group := range payload.Data.MessageMap {
		messages = append(messages, group...)
	}
	sort.SliceStable(messages, func(i, j int) bool {
		return asInt(messages[i]["index"]) < asInt(messages[j]["index"])
	})
	var found *generatedVideo
	for _, message := range messages {
		blocks := videoMessageBlocks(message["content"])
		for _, block := range blocks {
			if video := videoFromBlock(block); video != nil {
				found = video
			}
		}
	}
	return found, nil
}

func videoMessageBlocks(value any) []map[string]any {
	switch item := value.(type) {
	case string:
		var parsed any
		if json.Unmarshal([]byte(item), &parsed) == nil {
			return videoMessageBlocks(parsed)
		}
	case []any:
		out := make([]map[string]any, 0, len(item))
		for _, child := range item {
			out = append(out, mapValue(child))
		}
		return out
	case []map[string]any:
		return item
	}
	return nil
}

func videoFromBlock(block map[string]any) *generatedVideo {
	if len(block) == 0 {
		return nil
	}
	var found *generatedVideo
	var walk func(any)
	walk = func(value any) {
		switch item := value.(type) {
		case map[string]any:
			if vm, ok := item["video_model"]; ok {
				model := mapValue(vm)
				cover := firstNonEmpty(
					videoValueString(mapValue(mapValue(item["cover"])["image_thumb"])["url"]),
					videoValueString(mapValue(mapValue(item["cover"])["image_preview"])["url"]),
				)
				videos := videosFromModelValue(model, cover)
				if len(videos) > 0 {
					video := videos[0]
					video.VID = firstNonEmpty(videoValueString(item["vid"]), videoValueString(item["video_id"]), videoValueString(model["video_id"]), video.VID)
					video.Duration = asFloat(item["duration"])
					found = &video
					return
				}
			}
			for key, child := range item {
				if key == "video_model" {
					continue
				}
				walk(child)
			}
		case []any:
			for _, child := range item {
				walk(child)
			}
		case string:
			var parsed any
			if json.Unmarshal([]byte(item), &parsed) == nil {
				walk(parsed)
			}
		}
	}
	walk(block["content"])
	return found
}

func asFloat(value any) float64 {
	switch item := value.(type) {
	case float64:
		return item
	case float32:
		return float64(item)
	case json.Number:
		value, _ := item.Float64()
		return value
	case string:
		value, _ := strconv.ParseFloat(strings.TrimSpace(item), 64)
		return value
	}
	return 0
}

func retrieveConversationVideo(c credential, conversationID string, sender httpSender) (doubaoVideoResult, error) {
	result := doubaoVideoResult{
		ConversationID: conversationID,
		Model:          "seedance-2.0-fast",
		ModelValue:     conversationID,
		Videos:         []generatedVideo{},
	}
	var lastErr error
	for attempt := 0; attempt < videoRetrievePollAttempts; attempt++ {
		if attempt > 0 {
			time.Sleep(videoRetrievePollDelay)
		}
		video, err := latestConversationVideo(c, conversationID, sender)
		if err != nil {
			lastErr = err
			continue
		}
		if video != nil {
			result.Videos = []generatedVideo{*video}
			result.Vid = video.VID
			return result, nil
		}
	}
	if lastErr != nil {
		return result, lastErr
	}
	return result, pluginabi.NewError("upstream_timeout", fmt.Sprintf("视频仍在生成中，请稍后用会话 %s 取回，不要重新提交", conversationID), http.StatusGatewayTimeout)
}

func runVideoRetrieveOnly(req pluginapi.ExecutorRequest, c credential, conversationID string, sender httpSender) (string, doubaoVideoResult, error) {
	result, err := retrieveConversationVideo(c, conversationID, sender)
	if err != nil {
		return "", result, err
	}
	result.Model = req.Model
	return resultText(result), result, nil
}
