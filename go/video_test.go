package main

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

func agentSSE(events ...map[string]any) []byte {
	var builder strings.Builder
	for _, event := range events {
		raw, _ := json.Marshal(event)
		builder.WriteString("event: STREAM_CHUNK\ndata: ")
		builder.Write(raw)
		builder.WriteString("\n\n")
	}
	return []byte(builder.String())
}

func videoCredentialJSON(t *testing.T) []byte {
	t.Helper()
	raw, err := json.Marshal(credential{
		Type:     credentialProvider,
		Cookies:  map[string]string{"sessionid": "secret-session", "passport_csrf_token": "csrf", "s_v_web_id": "verify_browser"},
		DeviceID: "7000000000000000",
		WebID:    "7600000000000000000",
		FP:       "verify_test",
	})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func agentVideoEvent(taskID string, videoURL string, coverURL string) map[string]any {
	videoModel := map[string]any{
		"video_list": map[string]any{
			"video_1": map[string]any{
				"main_url": base64.StdEncoding.EncodeToString([]byte(videoURL)),
				"vwidth":   1280,
				"vheight":  720,
			},
		},
	}
	return map[string]any{
		"message_id": "assistant_1",
		"patch_op": []any{
			map[string]any{
				"patch_object": 1,
				"patch_type":   1,
				"patch_value": map[string]any{
					"content_block": []any{
						map[string]any{
							"block_type": 10084,
							"content": map[string]any{
								"video_model": videoModel,
								"poster_url":  coverURL,
							},
						},
					},
				},
			},
			map[string]any{
				"patch_object": 50,
				"patch_type":   1,
				"patch_value": map[string]any{
					"ext": map[string]any{
						"ai_creation_tool_list": `[{"task_id":"` + taskID + `","file_type":"video","tool_name":"text_to_video"}]`,
					},
				},
			},
		},
	}
}

func videoSkillPackResponse() pluginapi.HTTPResponse {
	return pluginapi.HTTPResponse{
		StatusCode: http.StatusOK,
		Body:       []byte(`{"code":0,"data":{"video_generation":{"meta":{"option_list":[{"value":"model","options":[{"show_name":"Seedance 2.0","value":"seedance_v2.0_std","is_default":false,"subscription_tag":"enhanced"},{"show_name":"Seedance 2.0 Fast","value":"seedance_v2.0","is_default":false},{"show_name":"Seedance 2.0 Mini","value":"seedance_v2.0_mini","is_default":true}]}]}}}}`),
	}
}

func TestVideoModelSelection(t *testing.T) {
	for _, model := range []string{"doubao-video", "seedance-2.5", "seedance-2.0", "seedance-2.0-fast", "seedance-2.0-mini", "seedance-future-model"} {
		if !isVideoModel(model) {
			t.Fatalf("isVideoModel(%q) = false", model)
		}
	}
	if isVideoModel("doubao-seed-2.0") {
		t.Fatal("chat model was classified as video")
	}
	if got := videoModelLabel("seedance-2.0-mini"); got != "Seedance 2.0 Mini" {
		t.Fatalf("label = %q", got)
	}
}

func TestResolveVideoModelUsesOfficialSkillPack(t *testing.T) {
	pack := videoSkillPack{
		Models: []videoModelOption{
			{Value: "seedance_v2.0_std", ShowName: "Seedance 2.0", SubscriptionTag: "enhanced"},
			{Value: "seedance_v2.0", ShowName: "Seedance 2.0 Fast"},
			{Value: "seedance_v2.0_mini", ShowName: "Seedance 2.0 Mini", Default: true},
		},
		DefaultModel: videoModelOption{Value: "seedance_v2.0_mini", ShowName: "Seedance 2.0 Mini", Default: true},
	}
	for requested, want := range map[string]string{
		"doubao-video":      "seedance_v2.0_mini",
		"seedance-2.0":      "seedance_v2.0_std",
		"seedance-2.0-fast": "seedance_v2.0",
		"seedance-2.0-mini": "seedance_v2.0_mini",
	} {
		option, err := resolveVideoModel(pack, requested)
		if err != nil || option.Value != want {
			t.Fatalf("resolve %s = %#v, %v; want %s", requested, option, err, want)
		}
	}
	if _, err := resolveVideoModel(pack, "seedance-2.5"); err == nil || !strings.Contains(err.Error(), "Seedance 2.5") {
		t.Fatalf("unavailable 2.5 should fail clearly: %v", err)
	}
}

func TestCollectVideoPlayInfo(t *testing.T) {
	root := map[string]any{
		"data": map[string]any{
			"play_info": map[string]any{
				"main":   "https://cdn.example/play.mp4",
				"width":  float64(1280),
				"height": float64(720),
			},
		},
	}
	videos := []generatedVideo{}
	collectVideoPlayInfo(root, &videos, map[string]struct{}{})
	if len(videos) != 1 || videos[0].URL != "https://cdn.example/play.mp4" || videos[0].Width != 1280 {
		t.Fatalf("play info = %#v", videos)
	}
}

func TestBuildVideoPayloadUsesVideoAbility(t *testing.T) {
	payload := buildVideoPayload("a dog", "9:16", "5 秒", "seedance_v2.0_std", "Seedance 2.0", "720p")
	clientMeta := mapValue(payload["client_meta"])
	if clientMeta["bot_id"] != videoAgentBotID {
		t.Fatalf("bot_id = %v", clientMeta["bot_id"])
	}
	message := mapValue(payload["messages"].([]any)[0])
	block := mapValue(message["content_block"].([]any)[0])
	text := fmtString(block, "content", "text_block", "text")
	if !strings.Contains(text, "生成视频：a dog，5s，720p") {
		t.Fatalf("video prompt missing fields: %s", text)
	}
	option := mapValue(payload["option"])
	if asInt(option["conversation_mode"]) != 1 || asInt(option["need_deep_think"]) != 0 {
		t.Fatalf("unexpected video option: %#v", option)
	}
	aggregate := mapValue(option["aggregate_params"])
	if aggregate["mention_skill_list"] != "[]" || aggregate["mention_ext"] != "[{}]" || aggregate["conversation_mode"] != "1" {
		t.Fatalf("unexpected aggregate params: %#v", aggregate)
	}
	ability := mapValue(payload["chat_ability"])
	if asInt(ability["ability_type"]) != 17 {
		t.Fatalf("chat_ability missing: %#v", ability)
	}
	var param map[string]any
	if err := json.Unmarshal([]byte(ability["ability_param"].(string)), &param); err != nil {
		t.Fatal(err)
	}
	if param["model"] != "seedance_v2.0_std" || param["ratio"] != "9:16" || asInt(param["duration"]) != 5 || param["resolution"] != "720p" {
		t.Fatalf("unexpected ability_param: %#v", param)
	}
}

func TestParseVideoAckMetadata(t *testing.T) {
	raw := []byte("event: SSE_ACK\ndata: {\"query_list\":[{\"message_index\":1}],\"ack_client_meta\":{\"conversation_id\":\"38453085203652866\",\"last_section_id\":\"38453085203653122\",\"msg_cursor\":2}}\n\n")
	result, err := parseDoubaoAgentResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if result.ConversationID != "38453085203652866" || result.SectionID != "38453085203653122" || result.LastMessageIndex != 2 {
		t.Fatalf("unexpected ack metadata: %+v", result)
	}
}

func TestBuildVideoConfirmPayload(t *testing.T) {
	payload := buildVideoConfirmPayload("38453085203652866", "38453085203653122", 2)
	clientMeta := mapValue(payload["client_meta"])
	if clientMeta["conversation_id"] != "38453085203652866" || clientMeta["last_section_id"] != "38453085203653122" || asInt(clientMeta["last_message_index"]) != 2 {
		t.Fatalf("unexpected client_meta: %#v", clientMeta)
	}
	message := mapValue(payload["messages"].([]any)[0])
	block := mapValue(message["content_block"].([]any)[0])
	if text := fmtString(block, "content", "text_block", "text"); text != "确认生成" {
		t.Fatalf("confirm text = %q", text)
	}
	if _, exists := payload["chat_ability"]; exists {
		t.Fatal("confirmation turn must not repeat chat_ability")
	}
	option := mapValue(payload["option"])
	if asInt(option["agent_mode"]) != 2 || option["need_create_conversation"] != false || mapValue(option["aggregate_params"])["mode_id"] != "1" {
		t.Fatalf("unexpected confirm option: %#v", option)
	}
}

func TestVideoAgentParamsMatchBrowserSession(t *testing.T) {
	c := credential{
		Type:     credentialProvider,
		Site:     siteCN,
		DeviceID: "7706030315161437730",
		WebID:    "7706030335150245418",
		Cookies:  map[string]string{"msToken": "stale-token", "s_v_web_id": "verify_browser"},
	}
	params := videoAgentParams(c)
	if params.Get("tea_uuid") != c.WebID {
		t.Fatalf("tea_uuid must match web_id: %q", params.Get("tea_uuid"))
	}
	if params.Get("msToken") != "" {
		t.Fatalf("video requests must not replay a stale msToken: %q", params.Get("msToken"))
	}
	if params.Get("pc_version") != "3.45.1" || params.Get("doubao_pc_version") != "3.45.1" {
		t.Fatalf("unexpected web versions: pc=%q doubao=%q", params.Get("pc_version"), params.Get("doubao_pc_version"))
	}
	if params.Get("fp") != "verify_browser" {
		t.Fatalf("unexpected fingerprint: %q", params.Get("fp"))
	}
}

func TestVideoTaskLeaseAndCooldown(t *testing.T) {
	resetVideoState()
	if err := acquireVideoTask("auth-a"); err != nil {
		t.Fatal(err)
	}
	if err := acquireVideoTask("auth-a"); err == nil {
		t.Fatal("second task on the same auth must be rejected")
	}
	if err := acquireVideoTask("auth-b"); err != nil {
		t.Fatalf("different auth should be independent: %v", err)
	}
	releaseVideoTask("auth-a")
	releaseVideoTask("auth-b")
	setVideoCooldown("auth-a", time.Now().Add(time.Hour), "quota reset")
	if err := acquireVideoTask("auth-a"); err == nil {
		t.Fatal("cooldown must reject the task")
	}
	if cleared := clearVideoCooldown("auth-a"); cleared != 1 {
		t.Fatalf("cleared = %d", cleared)
	}
	if err := acquireVideoTask("auth-a"); err != nil {
		t.Fatalf("task should be allowed after clearing cooldown: %v", err)
	}
	releaseVideoTask("auth-a")
}

func TestParseVideoCooldownReset(t *testing.T) {
	raw := []byte(`data: {"patch_value":{"ext":{"inner_paywall_cta_param":"{\"snapshot\":\"{\\\"reset_at\\\":1794571796361}\"}"}}}` + "\n\n")
	result, err := parseDoubaoAgentResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if result.CooldownUntil.IsZero() || result.CooldownUntil.UnixMilli() != 1794571796361 {
		t.Fatalf("cooldown = %v", result.CooldownUntil)
	}
}

func TestVideoManagementStatus(t *testing.T) {
	resetVideoState()
	if err := acquireVideoTask("auth-status"); err != nil {
		t.Fatal(err)
	}
	defer releaseVideoTask("auth-status")
	resp, err := handleManagementRequest(pluginapi.ManagementRequest{Method: "GET", Path: "/v0/management/doujie-oauth/video/status"})
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(resp.Body), "auth-status") {
		t.Fatalf("status response: %d %v %s", resp.StatusCode, err, resp.Body)
	}
	setVideoCooldown("auth-status", time.Now().Add(time.Hour), "quota reset")
	resp, err = handleManagementRequest(pluginapi.ManagementRequest{Method: "POST", Path: "/v0/management/doujie-oauth/video/cooldowns/clear", Body: []byte(`{"auth_id":"auth-status"}`)})
	if err != nil || resp.StatusCode != 200 || !strings.Contains(string(resp.Body), `"cleared":1`) {
		t.Fatalf("clear response: %d %v %s", resp.StatusCode, err, resp.Body)
	}
}

func TestSanitizeUpstreamRedactsURL(t *testing.T) {
	got := sanitizeUpstream("failed at https://cdn.example/video.mp4?token=secret&x=1 now")
	if strings.Contains(got, "token=secret") || !strings.Contains(got, "https://cdn.example/video.mp4") {
		t.Fatalf("redaction failed: %s", got)
	}
}

func resetVideoState() {
	videoStateMu.Lock()
	videoTasks = map[string]videoTaskState{}
	videoCooldowns = map[string]videoCooldownState{}
	videoStateMu.Unlock()
}

func fmtString(root map[string]any, path ...string) string {
	current := any(root)
	for _, key := range path {
		current = mapValue(current)[key]
	}
	return strings.TrimSpace(strings.Trim(fmtSprint(current), "<nil>"))
}

func fmtSprint(value any) string {
	raw, _ := json.Marshal(value)
	return strings.Trim(string(raw), `"`)
}

func TestExtractVideoRequestPlanAndConfirmation(t *testing.T) {
	payload := []byte(`{"model":"doubao-video","messages":[{"role":"user","content":"a dog in the snow"}]}`)
	prompt, confirmed, err := extractVideoRequest("openai", payload)
	if err != nil || prompt != "a dog in the snow" || confirmed {
		t.Fatalf("plan request: %q %v %v", prompt, confirmed, err)
	}

	payload = []byte(`{"model":"doubao-video","messages":[{"role":"user","content":"a dog in the snow"},{"role":"assistant","content":"plan"},{"role":"user","content":"确认生成"}]}`)
	prompt, confirmed, err = extractVideoRequest("openai", payload)
	if err != nil || prompt != "a dog in the snow" || !confirmed {
		t.Fatalf("confirmed request: %q %v %v", prompt, confirmed, err)
	}

	payload = []byte(`{"model":"doubao-video","confirm":true,"messages":[{"role":"user","content":"a dog in the snow"}]}`)
	_, confirmed, err = extractVideoRequest("openai", payload)
	if err != nil || !confirmed {
		t.Fatalf("explicit confirm: %v %v", confirmed, err)
	}
}

func TestVideoRatioAndDuration(t *testing.T) {
	for payload, want := range map[string]string{
		`{"ratio":"1:1"}`:         "1:1",
		`{"aspect_ratio":"9:16"}`: "9:16",
		`{"size":"1280x720"}`:     "16:9",
		`{"size":"720x1280"}`:     "9:16",
		`{}`:                      "16:9",
	} {
		got, err := videoRatioFromPayload([]byte(payload))
		if err != nil || got != want {
			t.Fatalf("%s: got %q want %q err=%v", payload, got, want, err)
		}
	}
	if got := videoDurationFromPayload("make a 10 秒 clip", []byte(`{}`)); got != "10 秒" {
		t.Fatalf("duration = %q", got)
	}
}

func TestParseDoubaoAgentResponse(t *testing.T) {
	raw := agentSSE(agentVideoEvent("task_video", "https://cdn.example/video.mp4", "https://cdn.example/cover.jpg"))
	result, err := parseDoubaoAgentResponse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if result.TaskID != "task_video" || len(result.Videos) != 1 {
		t.Fatalf("result = %#v", result)
	}
	if result.Videos[0].URL != "https://cdn.example/video.mp4" || result.Videos[0].CoverURL != "https://cdn.example/cover.jpg" {
		t.Fatalf("video = %#v", result.Videos[0])
	}
}

func TestExecuteVideoPlansBeforeGeneration(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	sender := &sequenceSender{}
	req := pluginapi.ExecutorRequest{
		Model:       "doubao-video",
		Format:      "openai",
		Payload:     []byte(`{"model":"doubao-video","messages":[{"role":"user","content":"a dog in the snow"}]}`),
		StorageJSON: videoCredentialJSON(t),
	}
	resp, err := executeVideo(req, sender)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resp.Payload), "视频生成方案") || !strings.Contains(string(resp.Payload), "确认生成") {
		t.Fatalf("plan response missing: %s", resp.Payload)
	}
	if len(sender.requests) != 0 {
		t.Fatalf("plan made upstream requests: %d", len(sender.requests))
	}
}

func TestExecuteVideoConfirmedOpenAIChat(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	sender := &sequenceSender{responses: []pluginapi.HTTPResponse{
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":9,"has_generating_task":false}}`)},
		videoSkillPackResponse(),
		{
			StatusCode: http.StatusOK,
			Body:       agentSSE(agentVideoEvent("task_1", "https://cdn.example/final.mp4", "https://cdn.example/cover.jpg")),
		},
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":9,"has_generating_task":false}}`)},
	}}
	req := pluginapi.ExecutorRequest{
		Model:       "seedance-2.0",
		Format:      "openai",
		Payload:     []byte(`{"model":"seedance-2.0","confirm":true,"messages":[{"role":"user","content":"a running dog"}]}`),
		StorageJSON: videoCredentialJSON(t),
	}
	resp, err := executeVideo(req, sender)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resp.Payload), "https://cdn.example/final.mp4") {
		t.Fatalf("payload lost video URL: %s", resp.Payload)
	}
	if len(sender.requests) != 4 || !strings.Contains(sender.requests[1].URL, "/samantha/skill/pack") || !strings.Contains(sender.requests[2].URL, "/chat/completion") {
		t.Fatalf("requests = %#v", sender.requests)
	}
	body := string(sender.requests[2].Body)
	if !strings.Contains(body, `"chat_ability"`) || !strings.Contains(body, `"ability_type":17`) || !strings.Contains(body, "seedance_v2.0_std") || !strings.Contains(body, "生成视频：a running dog") {
		t.Fatalf("submit body missing video ability: %s", body)
	}
	if strings.Contains(body, "skill://doubao-creative-video") {
		t.Fatalf("submit body still uses the quota-limited creative video skill: %s", body)
	}
	if !strings.Contains(sender.requests[2].URL, "aid=497858") || !strings.Contains(sender.requests[2].URL, "web_platform=browser") {
		t.Fatalf("agent URL missing updated params: %s", sender.requests[2].URL)
	}
}

func TestExecuteVideoSendsConfirmationTurn(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	plan := []byte("event: SSE_ACK\ndata: {\"query_list\":[{\"message_index\":1}],\"ack_client_meta\":{\"conversation_id\":\"38453085203652866\",\"last_section_id\":\"38453085203653122\",\"msg_cursor\":2}}\n\nevent: STREAM_CHUNK\ndata: {\"patch_op\":[{\"patch_value\":{\"content_block\":[{\"content\":{\"text_block\":{\"text\":\"请先确认参数\"}}}]}}]}\n\n")
	sender := &sequenceSender{responses: []pluginapi.HTTPResponse{
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":9,"has_generating_task":false}}`)},
		videoSkillPackResponse(),
		{StatusCode: http.StatusOK, Body: plan},
		{StatusCode: http.StatusOK, Body: agentSSE(agentVideoEvent("task_1", "https://cdn.example/final.mp4", "https://cdn.example/cover.jpg"))},
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":9,"has_generating_task":false}}`)},
	}}
	req := pluginapi.ExecutorRequest{
		Model:       "seedance-2.0",
		Format:      "openai",
		Payload:     []byte(`{"model":"seedance-2.0","confirm":true,"messages":[{"role":"user","content":"a running dog"}]}`),
		StorageJSON: videoCredentialJSON(t),
	}
	resp, err := executeVideo(req, sender)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resp.Payload), "https://cdn.example/final.mp4") {
		t.Fatalf("payload lost video URL: %s", resp.Payload)
	}
	if len(sender.requests) != 5 {
		t.Fatalf("expected five requests, got %d", len(sender.requests))
	}
	confirm := string(sender.requests[3].Body)
	if !strings.Contains(confirm, "确认生成") || !strings.Contains(confirm, "38453085203652866") || !strings.Contains(confirm, `"last_section_id":"38453085203653122"`) {
		t.Fatalf("confirmation turn missing metadata: %s", confirm)
	}
	if strings.Contains(confirm, "chat_ability") {
		t.Fatalf("confirmation turn must not repeat chat_ability: %s", confirm)
	}
}

func TestExecuteVideoFastAttachesFirstFrame(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	const imageData = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAADCAIAAAA2iEnWAAAAD0lEQVR4nGNg+M8AQigUAD7WBfvYlYOaAAAAAElFTkSuQmCC"
	sender := &sequenceSender{responses: []pluginapi.HTTPResponse{
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":9,"has_generating_task":false}}`)},
		videoSkillPackResponse(),
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"uri":"tos/first-frame"}}`)},
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"file_urls":[{"uri":"tos/first-frame","main_url":"https://cdn.example/first-frame.png"}]}}`)},
		{StatusCode: http.StatusOK, Body: agentSSE(agentVideoEvent("task_fast", "https://cdn.example/fast.mp4", "https://cdn.example/cover.jpg"))},
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":8,"has_generating_task":false}}`)},
	}}
	req := pluginapi.ExecutorRequest{
		Model:  "seedance-2.0-fast",
		Format: "openai",
		Payload: []byte(`{"model":"seedance-2.0-fast","confirm":true,"ratio":"16:9","seconds":4,"messages":[{"role":"user","content":[{"type":"text","text":"a walking hero"},{"type":"image_url","image_url":{"url":"` + imageData + `"}}]}]}`),
		StorageJSON: videoCredentialJSON(t),
	}
	resp, err := executeVideo(req, sender)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(resp.Payload), "https://cdn.example/fast.mp4") || len(sender.requests) != 6 {
		t.Fatalf("response=%s requests=%#v", resp.Payload, sender.requests)
	}
	if resp.Metadata["upstream_model"] != "seedance-2.0-fast" {
		t.Fatalf("upstream model = %v", resp.Metadata["upstream_model"])
	}
	upload := sender.requests[2]
	if !strings.Contains(upload.URL, "/samantha/pages/upload_image") || !strings.HasPrefix(upload.Headers.Get("Content-Type"), "multipart/form-data; boundary=") {
		t.Fatalf("upload request = %#v", upload)
	}
	resolve := sender.requests[3]
	if !strings.Contains(resolve.URL, "/alice/message/get_file_url") || !strings.Contains(string(resolve.Body), `"uris":["tos/first-frame"]`) {
		t.Fatalf("resolve request = %#v body=%s", resolve, resolve.Body)
	}
	var submitted map[string]any
	if err := json.Unmarshal(sender.requests[4].Body, &submitted); err != nil {
		t.Fatal(err)
	}
	message := mapValue(submitted["messages"].([]any)[0])
	blocks := message["content_block"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("content blocks = %#v", blocks)
	}
	attachmentBlock := mapValue(blocks[0])
	if asInt(attachmentBlock["block_type"]) != 10052 {
		t.Fatalf("attachment block = %#v", attachmentBlock)
	}
	attachmentBlockContent := mapValue(attachmentBlock["content"])
	attachments := mapValue(attachmentBlockContent["attachment_block"])["attachments"].([]any)
	attachment := mapValue(attachments[0])
	image := mapValue(attachment["image"])
	imageOri := mapValue(image["image_ori"])
	if asInt(attachment["type"]) != 1 || image["uri"] != "tos/first-frame" || imageOri["url"] != "https://cdn.example/first-frame.png" || asInt(imageOri["width"]) != 2 || asInt(imageOri["height"]) != 3 {
		t.Fatalf("attachment = %#v", attachment)
	}
	if asInt(mapValue(blocks[1])["block_type"]) != 10000 || !strings.Contains(fmtString(mapValue(blocks[1]), "content", "text_block", "text"), "首帧参考") {
		t.Fatalf("text block = %#v", blocks[1])
	}
}

func TestExecuteVideoRejectsFirstFrameOnOtherModels(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	sender := &sequenceSender{}
	req := pluginapi.ExecutorRequest{
		Model:       "seedance-2.0-mini",
		Format:      "openai",
		Payload:     []byte(`{"model":"seedance-2.0-mini","confirm":true,"messages":[{"role":"user","content":[{"type":"text","text":"walk"},{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAIAAAADCAIAAAA2iEnWAAAAD0lEQVR4nGNg+M8AQigUAD7WBfvYlYOaAAAAAElFTkSuQmCC"}}]}]}`),
		StorageJSON: videoCredentialJSON(t),
	}
	if _, err := executeVideo(req, sender); err == nil || !strings.Contains(err.Error(), "seedance-2.0-fast only") {
		t.Fatalf("error = %v", err)
	}
	if len(sender.requests) != 0 {
		t.Fatalf("rejected request reached upstream: %#v", sender.requests)
	}
}

func conversationVideoResponse(conversationID string, videoURL string) []byte {
	videoModel := map[string]any{
		"video_id": "vid-returned",
		"video_list": map[string]any{
			"video_1": map[string]any{
				"main_url": base64.StdEncoding.EncodeToString([]byte(videoURL)),
				"vwidth":   1280,
				"vheight":  720,
			},
		},
	}
	blockContent := map[string]any{
		"media": []any{map[string]any{
			"creation": map[string]any{
				"id": "creation-returned",
				"video": map[string]any{
					"vid":         "vid-returned",
					"duration":    4.065,
					"video_model": string(mustJSON(videoModel)),
				},
			},
		}},
	}
	messageContent := string(mustJSON([]any{map[string]any{
		"block_type": 10084,
		"content":    string(mustJSON(blockContent)),
	}}))
	raw, _ := json.Marshal(map[string]any{
		"code": 0,
		"data": map[string]any{
			"conversation_id": conversationID,
			"message_map": map[string]any{
				"group": []any{map[string]any{"index": 12, "content": messageContent}},
			},
		},
	})
	return raw
}

func TestExecuteVideoFastRetrievesReturnedVideo(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	oldDelay, oldAttempts := videoRetrievePollDelay, videoRetrievePollAttempts
	videoRetrievePollDelay, videoRetrievePollAttempts = time.Millisecond, 2
	defer func() { videoRetrievePollDelay, videoRetrievePollAttempts = oldDelay, oldAttempts }()
	sender := &sequenceSender{responses: []pluginapi.HTTPResponse{{
		StatusCode: http.StatusOK,
		Body:       conversationVideoResponse("conv-existing", "https://cdn.example/returned.mp4"),
	}}}
	req := pluginapi.ExecutorRequest{
		Model:       "seedance-2.0-fast",
		Format:      "openai",
		Payload:     []byte(`{"model":"seedance-2.0-fast","retrieve_only":true,"conversation_id":"conv-existing"}`),
		StorageJSON: videoCredentialJSON(t),
	}
	resp, err := executeVideo(req, sender)
	if err != nil {
		t.Fatal(err)
	}
	if len(sender.requests) != 1 || !strings.Contains(sender.requests[0].URL, "/alice/conversation/latest_messagelist") {
		t.Fatalf("retrieve requests = %#v", sender.requests)
	}
	if strings.Contains(sender.requests[0].URL, "/chat/completion") || !strings.Contains(string(sender.requests[0].Body), `"conversation_id":"conv-existing"`) {
		t.Fatalf("retrieve request submitted generation: %#v", sender.requests[0])
	}
	if !strings.Contains(string(resp.Payload), "https://cdn.example/returned.mp4") || resp.Metadata["video_count"] != 1 {
		t.Fatalf("retrieve response = %s metadata=%#v", resp.Payload, resp.Metadata)
	}
}

func TestExecuteVideoFastPollsConversationAfterAck(t *testing.T) {
	if err := configure(nil); err != nil {
		t.Fatal(err)
	}
	oldDelay, oldAttempts := videoRetrievePollDelay, videoRetrievePollAttempts
	videoRetrievePollDelay, videoRetrievePollAttempts = time.Millisecond, 2
	defer func() { videoRetrievePollDelay, videoRetrievePollAttempts = oldDelay, oldAttempts }()
	ack := []byte("event: SSE_ACK\ndata: {\"ack_client_meta\":{\"conversation_id\":\"conv-ack\",\"last_section_id\":\"section-1\",\"msg_cursor\":2}}\n\nevent: STREAM_CHUNK\ndata: {\"patch_op\":[{\"patch_value\":{\"content_block\":[{\"content\":{\"text_block\":{\"text\":\"视频正在生成中\"}}}]}}]}\n\n")
	sender := &sequenceSender{responses: []pluginapi.HTTPResponse{
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":9,"has_generating_task":false}}`)},
		videoSkillPackResponse(),
		{StatusCode: http.StatusOK, Body: ack},
		{StatusCode: http.StatusOK, Body: ack},
		{StatusCode: http.StatusOK, Body: conversationVideoResponse("conv-ack", "https://cdn.example/ack-returned.mp4")},
		{StatusCode: http.StatusOK, Body: []byte(`{"code":0,"data":{"remain_count":8,"has_generating_task":false}}`)},
	}}
	req := pluginapi.ExecutorRequest{
		Model:       "seedance-2.0-fast",
		Format:      "openai",
		Payload:     []byte(`{"model":"seedance-2.0-fast","confirm":true,"messages":[{"role":"user","content":"a walking hero"}]}`),
		StorageJSON: videoCredentialJSON(t),
	}
	resp, err := executeVideo(req, sender)
	if err != nil {
		t.Fatal(err)
	}
	if len(sender.requests) != 6 || !strings.Contains(string(resp.Payload), "https://cdn.example/ack-returned.mp4") {
		t.Fatalf("response=%s requests=%#v", resp.Payload, sender.requests)
	}
	if !strings.Contains(sender.requests[4].URL, "/alice/conversation/latest_messagelist") {
		t.Fatalf("video was not retrieved from the same conversation: %s", sender.requests[4].URL)
	}
}

func TestParseDoubaoAgentStreamError(t *testing.T) {
	raw := []byte("event: STREAM_ERROR\ndata: {\"error_code\":710022004,\"error_msg\":\"rate limited\"}\n\n")
	_, err := parseDoubaoAgentResponse(raw)
	if err == nil || !strings.Contains(err.Error(), "verification") {
		t.Fatalf("unexpected error: %v", err)
	}
}
