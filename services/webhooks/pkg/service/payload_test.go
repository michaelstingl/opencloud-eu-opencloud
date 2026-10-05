package service

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/opencloud-eu/reva/v2/pkg/events/raw"
)

func uploadEnvelope(t *testing.T, change func(map[string]any, *raw.RawEvent)) []byte {
	t.Helper()
	u := map[string]any{"Failed": false, "IsVersion": false, "Timestamp": map[string]any{"seconds": 1791117526, "nanos": 850387181}, "FileRef": map[string]any{"resource_id": map[string]any{"storage_id": "provider", "space_id": "space", "opaque_id": "space"}, "path": "./folder/file.txt"}}
	e := raw.RawEvent{Metadata: map[string]string{"eventtype": "events.UploadReady", "eventid": "original-id"}}
	if change != nil {
		change(u, &e)
	}
	var err error
	e.Payload, err = json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestPayload(t *testing.T) {
	tests := []struct {
		name              string
		mutate            func(map[string]any, *raw.RawEvent)
		excluded, invalid bool
	}{
		{name: "valid"},
		{name: "other event", mutate: func(u map[string]any, e *raw.RawEvent) { e.Metadata["eventtype"] = "events.SpaceCreated" }, excluded: true},
		{name: "missing type", mutate: func(u map[string]any, e *raw.RawEvent) { delete(e.Metadata, "eventtype") }, invalid: true},
		{name: "missing ID", mutate: func(u map[string]any, e *raw.RawEvent) { delete(e.Metadata, "eventid") }, invalid: true},
		{name: "failed", mutate: func(u map[string]any, e *raw.RawEvent) { u["Failed"] = true }, excluded: true},
		{name: "version", mutate: func(u map[string]any, e *raw.RawEvent) { u["IsVersion"] = true }, excluded: true},
		{name: "absent flag", mutate: func(u map[string]any, e *raw.RawEvent) { delete(u, "Failed") }, invalid: true},
		{name: "null flag", mutate: func(u map[string]any, e *raw.RawEvent) { u["IsVersion"] = nil }, invalid: true},
		{name: "missing reference", mutate: func(u map[string]any, e *raw.RawEvent) { delete(u, "FileRef") }, invalid: true},
		{name: "missing timestamp", mutate: func(u map[string]any, e *raw.RawEvent) { delete(u, "Timestamp") }, invalid: true},
		{name: "timestamp bound", mutate: func(u map[string]any, e *raw.RawEvent) { u["Timestamp"] = map[string]any{"seconds": 253402300800} }, invalid: true},
		{name: "nanoseconds bound", mutate: func(u map[string]any, e *raw.RawEvent) {
			u["Timestamp"] = map[string]any{"seconds": 1, "nanos": 1000000000}
		}, invalid: true},
		{name: "non-root reference", mutate: func(u map[string]any, e *raw.RawEvent) {
			u["FileRef"].(map[string]any)["resource_id"].(map[string]any)["opaque_id"] = "child"
		}, invalid: true},
		{name: "other provider", mutate: func(u map[string]any, e *raw.RawEvent) {
			u["FileRef"].(map[string]any)["resource_id"].(map[string]any)["storage_id"] = "other"
		}, excluded: true},
	}
	for _, p := range []string{".space", "./.space/file", "folder/../file", "/absolute", ".", "", "file\x00"} {
		p := p
		tests = append(tests, struct {
			name              string
			mutate            func(map[string]any, *raw.RawEvent)
			excluded, invalid bool
		}{p, func(u map[string]any, e *raw.RawEvent) { u["FileRef"].(map[string]any)["path"] = p }, strings.Contains(p, ".space"), !strings.Contains(p, ".space")})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := uploadEnvelope(t, tt.mutate)
			got, id, err := payload(b, "provider$space")
			if (err != nil) != tt.invalid {
				t.Fatalf("error=%v invalid=%v", err, tt.invalid)
			}
			if tt.invalid {
				return
			}
			if tt.excluded {
				if got != nil {
					t.Fatalf("excluded body=%s", got)
				}
				return
			}
			want := `{"id":"original-id","type":"file.uploaded","space_id":"provider$space","path":"./folder/file.txt","time":"2026-10-04T12:38:46.850387181Z"}`
			if string(got) != want || id != "original-id" {
				t.Fatalf("got %s id=%s", got, id)
			}
			again, _, _ := payload(b, "provider$space")
			if string(again) != string(got) {
				t.Fatal("nondeterministic payload")
			}
		})
	}
	for _, bad := range []string{"{", "null", `{"Metadata":{"eventtype":"events.UploadReady"},"Payload":"e30="}`} {
		if _, _, err := payload([]byte(bad), "provider$space"); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}
