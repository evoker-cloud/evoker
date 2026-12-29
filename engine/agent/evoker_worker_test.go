// SPDX-License-Identifier: AGPL-3.0-only
package agent

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	actool "github.com/Autumn-27/norma/tool"
)

func TestEvokerWorkerBudgetAndAssets(t *testing.T) {
	t.Setenv("EVOKER_HOSTED", "true")
	clear, err := EvokerRegisterAssets(map[int64]string{7: "https://example.com"})
	if err != nil {
		t.Fatal(err)
	}
	defer clear()
	ts := NewToolSet(nil, "worker")
	tools := evokerHostedTools("worker", ts.WorkerTools())
	prompt := workerSystem("proxy", "cert", "data", "work")
	if prompt != evokerWorkerPrompt {
		t.Fatal("hosted prompt changed")
	}
	size := len(prompt)
	for _, tool := range tools {
		def, err := json.Marshal(map[string]any{"type": "function", "function": map[string]any{"name": tool.Name(), "description": tool.Description(), "parameters": tool.InputSchema()}})
		if err != nil {
			t.Fatal(err)
		}
		size += len(def)
		if tool.Name() == "insert_assets" {
			t.Fatal("scope expansion")
		}
	}
	t.Logf("worker: %d tools, %d bytes for fixed prompt and schemas", len(tools), size)
	if size > 3700 || len(tools) != 6 {
		t.Fatal("worker tool budget exceeded")
	}
	var invoked bool
	base := writeTool("report_finding", "", obj(nil), func(context.Context, json.RawMessage) (actool.Result, error) {
		invoked = true
		return actool.Text("saved"), nil
	})
	for _, role := range []string{"worker", "mainagent"} {
		scoped := evokerHostedTools(role, []actool.CoreTool{base, ts.listAssets()})
		raw, _ := json.Marshal(scoped[0].InputSchema()["required"])
		if !strings.Contains(string(raw), "asset_ids") {
			t.Fatal("missing asset requirement")
		}
		res, err := scoped[1].Call(context.Background(), json.RawMessage("{}"), nil)
		if err != nil || !strings.Contains(res.Content[0].Text, "https://example.com") {
			t.Fatal("missing registered asset")
		}
		invoked = false
		for _, in := range []string{`{}`, `{"asset_ids":[]}`, `{"asset_ids":[0]}`, `{"asset_ids":[7,8]}`, `{"asset_ids":["7"]}`} {
			res, err := scoped[0].Call(context.Background(), json.RawMessage(in), nil)
			if err != nil || !res.IsError || invoked {
				t.Fatal("unbound finding reached writer", in)
			}
		}
		res, err = scoped[0].Call(context.Background(), json.RawMessage(`{"asset_ids":[7],"summary":"test","vulnclass":"fixture","evidence":"fixture","severity":"low"}`), nil)
		if err != nil || res.IsError || !invoked {
			t.Fatal("valid finding rejected")
		}
	}
}

func TestEvokerMailboxSharedPermit(t *testing.T) {
	t.Setenv("EVOKER_HOSTED", "true")
	t.Setenv("EVOKER_RUN_CREDENTIAL", "evrun_fixture")
	entered, release := make(chan struct{}, 1), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		entered <- struct{}{}
		w.WriteHeader(200)
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
			return
		}
		io.WriteString(w, "{}")
	}))
	defer server.Close()
	t.Setenv("EVOKER_MODEL_BASE_URL", server.URL+"/v1")
	ctx, stop := context.WithTimeout(context.Background(), 3*time.Second)
	defer stop()
	model := func(ctx context.Context) (*http.Response, error) {
		req, _ := http.NewRequestWithContext(evokerRole(ctx, "planner"), "POST", server.URL+"/v1/chat/completions", strings.NewReader("{}"))
		return evokerRoundTrip(&fakeRT{}, req)
	}
	resp, err := model(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	inspect := func(ctx context.Context) error {
		result, err := evokerInspectionTool().Call(ctx, json.RawMessage("{}"), nil)
		if err == nil && result.IsError {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	short, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()
	if err := inspect(short); err != context.DeadlineExceeded {
		t.Fatal("inspection must cancel while waiting", err)
	}
	select {
	case <-entered:
		t.Fatal("inspection overlapped model")
	default:
	}
	done := make(chan error, 1)
	go func() { done <- inspect(ctx) }()
	resp.Body.Close()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("inspection blocked after close")
	}
	short2, cancel2 := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel2()
	if _, err := model(short2); err != context.DeadlineExceeded {
		t.Fatal("model overlapped inspection", err)
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	resp, err = model(ctx)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
}
