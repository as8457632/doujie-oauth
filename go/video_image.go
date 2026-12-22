package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"

	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginabi"
	"github.com/router-for-me/CLIProxyAPI/v8/sdk/pluginapi"
)

const maxVideoFrameBytes = 5 << 20

type videoFirstFrame struct {
	Data          []byte
	Format        string
	Name          string
	Width, Height int
}

func extractVideoFirstFrame(payload []byte) (*videoFirstFrame, error) {
	var root any
	if json.Unmarshal(payload, &root) != nil {
		return nil, nil
	}
	var images []string
	collectVideoImages(root, &images)
	if len(images) == 0 {
		return nil, nil
	}
	if len(images) > 1 {
		return nil, fmt.Errorf("seedance-2.0-fast accepts one first-frame image")
	}
	return decodeVideoFirstFrame(images[0])
}

func collectVideoImages(value any, images *[]string) {
	switch item := value.(type) {
	case map[string]any:
		if raw, ok := item["image_url"]; ok {
			if image := videoImageURL(raw); image != "" {
				*images = append(*images, image)
			}
		}
		if strings.EqualFold(videoValueString(item["type"]), "image") {
			source := mapValue(item["source"])
			if strings.EqualFold(videoValueString(source["type"]), "base64") {
				mediaType := videoValueString(source["media_type"])
				if data := videoValueString(source["data"]); mediaType != "" && data != "" {
					*images = append(*images, "data:"+mediaType+";base64,"+data)
				}
			}
		}
		for key, child := range item {
			if key != "image_url" {
				collectVideoImages(child, images)
			}
		}
	case []any:
		for _, child := range item {
			collectVideoImages(child, images)
		}
	}
}

func videoImageURL(value any) string {
	switch item := value.(type) {
	case string:
		return strings.TrimSpace(item)
	case map[string]any:
		return videoValueString(item["url"])
	}
	return ""
}

func decodeVideoFirstFrame(raw string) (*videoFirstFrame, error) {
	header, encoded, ok := strings.Cut(strings.TrimSpace(raw), ",")
	if !ok || !strings.HasPrefix(strings.ToLower(header), "data:image/") || !strings.HasSuffix(strings.ToLower(header), ";base64") {
		return nil, fmt.Errorf("first-frame image must be a base64 PNG or JPEG data URI")
	}
	mediaType := strings.TrimSuffix(strings.TrimPrefix(strings.ToLower(header), "data:"), ";base64")
	format := strings.TrimPrefix(mediaType, "image/")
	if format != "png" && format != "jpeg" {
		return nil, fmt.Errorf("first-frame image must be PNG or JPEG")
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(data) == 0 {
		return nil, fmt.Errorf("first-frame image has invalid base64 data")
	}
	if len(data) > maxVideoFrameBytes {
		return nil, fmt.Errorf("first-frame image exceeds 5 MiB")
	}
	cfg, decodedFormat, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || decodedFormat != format {
		return nil, fmt.Errorf("first-frame image data does not match its MIME type")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 16384 || cfg.Height > 16384 || int64(cfg.Width)*int64(cfg.Height) > 40_000_000 {
		return nil, fmt.Errorf("first-frame image dimensions are invalid or too large")
	}
	return &videoFirstFrame{
		Data: data, Format: format, Name: "first-frame." + format, Width: cfg.Width, Height: cfg.Height,
	}, nil
}

func uploadVideoFirstFrame(c credential, frame *videoFirstFrame, sender httpSender) (map[string]any, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	header := make(textproto.MIMEHeader)
	header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="data"; filename="%s"`, frame.Name))
	header.Set("Content-Type", "image/"+frame.Format)
	part, err := writer.CreatePart(header)
	if err != nil {
		return nil, pluginImageError("first-frame multipart failed")
	}
	if _, err = part.Write(frame.Data); err != nil {
		return nil, pluginImageError("first-frame upload encoding failed")
	}
	if writer.WriteField("file_type", frame.Format) != nil || writer.Close() != nil {
		return nil, pluginImageError("first-frame upload encoding failed")
	}
	headers := videoRequestHeaders(c, "*/*")
	headers.Set("Content-Type", writer.FormDataContentType())
	resp, err := sender.Do(pluginapi.HTTPRequest{
		Method:  http.MethodPost,
		URL:     c.profile().Root + "/samantha/pages/upload_image?" + videoAgentParams(c).Encode(),
		Headers: headers,
		Body:    body.Bytes(),
	})
	if err != nil {
		return nil, pluginImageError("Doubao image upload transport failed")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, upstreamError(resp.StatusCode, resp.Body)
	}
	var uploaded struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Msg     string `json:"msg"`
		Data    struct {
			URI string `json:"uri"`
		} `json:"data"`
	}
	if json.Unmarshal(resp.Body, &uploaded) != nil {
		return nil, pluginImageError("Doubao image upload response was invalid")
	}
	if uploaded.Code != 0 || strings.TrimSpace(uploaded.Data.URI) == "" {
		return nil, pluginImageError(firstNonEmpty(uploaded.Message, uploaded.Msg, "Doubao image upload returned no URI"))
	}
	uri := strings.TrimSpace(uploaded.Data.URI)
	resolvedResp, err := doVideoJSONRequest(c, "/alice/message/get_file_url", mustJSON(map[string]any{
		"uris": []string{uri}, "type": "image", "format": frame.Format, "expire_second": 3600,
	}), sender)
	if err != nil {
		return nil, err
	}
	var resolved struct {
		Data struct {
			URLs []struct {
				URI     string `json:"uri"`
				MainURL string `json:"main_url"`
				URL     string `json:"url"`
			} `json:"file_urls"`
		} `json:"data"`
	}
	if json.Unmarshal(resolvedResp.Body, &resolved) != nil || len(resolved.Data.URLs) == 0 {
		return nil, pluginImageError("Doubao returned no URL for the uploaded first frame")
	}
	info := resolved.Data.URLs[0]
	cdnURL := firstNonEmpty(info.MainURL, info.URL)
	if !strings.HasPrefix(cdnURL, "https://") {
		return nil, pluginImageError("Doubao returned an invalid first-frame URL")
	}
	if strings.TrimSpace(info.URI) != "" {
		uri = info.URI
	}
	return map[string]any{
		"type": 1, "identifier": randomUUID(), "parse_state": 0, "review_state": 0,
		"image": map[string]any{
			"name": frame.Name, "uri": uri,
			"image_ori": map[string]any{
				"url": cdnURL, "width": frame.Width, "height": frame.Height,
				"format": frame.Format, "url_formats": map[string]any{},
			},
		},
	}, nil
}

func videoAttachmentBlock(attachment map[string]any) map[string]any {
	return map[string]any{
		"block_type": 10052, "block_id": randomUUID(), "parent_id": "",
		"meta_info": []any{}, "append_fields": []any{}, "is_finish": true, "patch_type": 2,
		"content": map[string]any{
			"attachment_block": map[string]any{"attachments": []any{attachment}},
			"pc_event_block":   "",
		},
	}
}

func pluginImageError(message string) error {
	return pluginabi.NewError("upstream_error", sanitizeUpstream(message), http.StatusBadGateway)
}
