package wave

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

const (
	EventBlockFile        = "blockfile"
	EventBlockClose       = "blockclose"
	EventControllerStatus = "controllerstatus"
)

type Block struct {
	WindowID    string         `json:"windowid"`
	WorkspaceID string         `json:"workspaceid"`
	TabID       string         `json:"tabid"`
	BlockID     string         `json:"blockid"`
	Meta        map[string]any `json:"meta"`
}

func (b Block) View() string {
	return metaString(b.Meta, "view")
}

func (b Block) Title() string {
	for _, key := range []string{"display:name", "frame:title", "title"} {
		if value := metaString(b.Meta, key); value != "" {
			return value
		}
	}
	return ""
}

type Tab struct {
	OID   string `json:"oid"`
	Name  string `json:"name"`
	TabID string `json:"-"`
}

type BlockInfo struct {
	BlockID     string `json:"blockid"`
	TabID       string `json:"tabid"`
	WorkspaceID string `json:"workspaceid"`
	Block       struct {
		RuntimeOpts *struct {
			TermSize struct {
				Cols int `json:"cols"`
				Rows int `json:"rows"`
			} `json:"termsize"`
		} `json:"runtimeopts"`
	} `json:"block"`
}

func (c *Client) ListBlocks(ctx context.Context, workspaceID string) ([]Block, error) {
	request := map[string]any{}
	if workspaceID != "" {
		request["workspaceid"] = workspaceID
	}
	var blocks []Block
	if err := c.call(ctx, "blockslist", request, &blocks, "", defaultTimeout); err != nil {
		return nil, err
	}
	return blocks, nil
}

func (c *Client) GetTab(ctx context.Context, tabID string) (*Tab, error) {
	var tab Tab
	if err := c.call(ctx, "gettab", tabID, &tab, "", defaultTimeout); err != nil {
		return nil, err
	}
	tab.TabID = tabID
	return &tab, nil
}

func (c *Client) BlockInfo(ctx context.Context, blockID string) (*BlockInfo, error) {
	var info BlockInfo
	if err := c.call(ctx, "blockinfo", blockID, &info, "", defaultTimeout); err != nil {
		return nil, err
	}
	return &info, nil
}

func (c *Client) DebugTerm(ctx context.Context, blockID string, size int64) (int64, []byte, error) {
	var result struct {
		Offset int64  `json:"offset"`
		Data64 string `json:"data64"`
	}
	request := map[string]any{"blockid": blockID, "size": size}
	if err := c.call(ctx, "debugterm", request, &result, "", defaultTimeout); err != nil {
		return 0, nil, err
	}
	if result.Data64 == "" {
		return result.Offset, nil, nil
	}
	data, err := base64.StdEncoding.DecodeString(result.Data64)
	if err != nil {
		return 0, nil, localizedErrorf("could not parse the Wave terminal snapshot: %w", "解析 Wave 终端快照失败: %w", err)
	}
	return result.Offset, data, nil
}

func (c *Client) Subscribe(ctx context.Context, event string, scopes []string) error {
	c.subMu.Lock()
	c.subscriptions[event] = mergeStrings(c.subscriptions[event], scopes)
	activeScopes := append([]string(nil), c.subscriptions[event]...)
	c.subMu.Unlock()
	request := map[string]any{
		"event":  event,
		"scopes": activeScopes,
	}
	return c.call(ctx, "eventsub", request, nil, "", defaultTimeout)
}

func mergeStrings(existing, additions []string) []string {
	result := append([]string(nil), existing...)
	seen := make(map[string]bool, len(result)+len(additions))
	for _, value := range result {
		seen[value] = true
	}
	for _, value := range additions {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func (c *Client) ControllerInput(ctx context.Context, blockID string, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	request := map[string]any{
		"blockid":     blockID,
		"inputdata64": base64.StdEncoding.EncodeToString(data),
	}
	return c.call(ctx, "controllerinput", request, nil, "", defaultTimeout)
}

func (c *Client) ControllerResync(ctx context.Context, tabID, blockID string, cols, rows int) error {
	rtOpts := map[string]any{}
	if cols > 0 && rows > 0 {
		rtOpts["termsize"] = map[string]int{"cols": cols, "rows": rows}
	}
	request := map[string]any{
		"tabid":   tabID,
		"blockid": blockID,
		"rtopts":  rtOpts,
	}
	return c.call(ctx, "controllerresync", request, nil, "", 15*time.Second)
}

type CreateBlockRequest struct {
	TabID         string
	Meta          map[string]any
	Focused       bool
	TargetBlockID string
	TargetAction  string
}

func (c *Client) CreateBlock(ctx context.Context, request CreateBlockRequest) (string, error) {
	data := map[string]any{
		"tabid": request.TabID,
		"blockdef": map[string]any{
			"meta": request.Meta,
		},
		"focused": request.Focused,
	}
	if request.TargetBlockID != "" {
		data["targetblockid"] = request.TargetBlockID
	}
	if request.TargetAction != "" {
		data["targetaction"] = request.TargetAction
	}
	var raw json.RawMessage
	if err := c.call(ctx, "createblock", data, &raw, "", defaultTimeout); err != nil {
		return "", err
	}
	blockID, err := parseORef(raw)
	if err != nil {
		return "", err
	}
	if blockID == "" {
		return "", localizedError("Wave did not return an ID for the new terminal pane", "没有从 Wave 获取新终端面板 ID")
	}
	return blockID, nil
}

func parseORef(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var reference string
	if err := json.Unmarshal(raw, &reference); err == nil {
		reference = strings.TrimSpace(reference)
		if parsed, ok := strings.CutPrefix(reference, "block:"); ok {
			reference = parsed
		}
		return reference, nil
	}
	var object struct {
		OID string `json:"oid"`
	}
	if err := json.Unmarshal(raw, &object); err != nil {
		return "", localizedErrorf("could not parse the Wave block reference: %w", "解析 Wave block 引用失败: %w", err)
	}
	return strings.TrimSpace(object.OID), nil
}

func (c *Client) DeleteBlock(ctx context.Context, blockID string) error {
	return c.call(ctx, "deleteblock", map[string]any{"blockid": blockID}, nil, "", defaultTimeout)
}

type FileEventData struct {
	ZoneID   string `json:"zoneid"`
	FileName string `json:"filename"`
	FileOp   string `json:"fileop"`
	Data64   string `json:"data64"`
}

type ControllerStatus struct {
	BlockID         string `json:"blockid"`
	ShellProcStatus string `json:"shellprocstatus"`
	ExitCode        int    `json:"shellprocexitcode"`
}

func (e Event) FileData() (*FileEventData, error) {
	var data FileEventData
	if err := json.Unmarshal(e.Data, &data); err != nil {
		return nil, err
	}
	return &data, nil
}

func (e Event) ControllerStatus() (*ControllerStatus, error) {
	var status ControllerStatus
	if err := json.Unmarshal(e.Data, &status); err != nil {
		return nil, err
	}
	return &status, nil
}

func (e Event) ClosedBlockID() string {
	var blockID string
	if err := json.Unmarshal(e.Data, &blockID); err == nil {
		return blockID
	}
	return ""
}

func metaString(meta map[string]any, key string) string {
	value := meta[key]
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed)
	case json.Number:
		return typed.String()
	default:
		return ""
	}
}
