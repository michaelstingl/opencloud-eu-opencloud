// Package service delivers selected upload events to a fixed HTTPS receiver.
package service

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"time"

	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"
	"github.com/opencloud-eu/reva/v2/pkg/events"
	"github.com/opencloud-eu/reva/v2/pkg/events/raw"
	"github.com/opencloud-eu/reva/v2/pkg/storagespace"
)

// payload returns nil for intentionally excluded events. Errors retain responsibility.
func payload(data []byte, spaceID string) ([]byte, string, error) {
	var envelope raw.RawEvent
	err := json.Unmarshal(data, &envelope)
	if err != nil {
		return nil, "", errors.New("invalid event envelope")
	}
	id := envelope.Metadata[events.MetadatakeyEventID]
	typ := envelope.Metadata[events.MetadatakeyEventType]
	if typ == "" {
		return nil, id, errors.New("missing event type")
	}
	if typ != "events.UploadReady" {
		return nil, id, nil
	}
	// Pointers distinguish false from an absent/null flag in malformed input.
	var upload struct {
		FileRef   *provider.Reference `json:"FileRef"`
		Failed    *bool               `json:"Failed"`
		IsVersion *bool               `json:"IsVersion"`
		Timestamp *struct {
			Seconds *uint64 `json:"seconds"`
			Nanos   uint32  `json:"nanos"`
		} `json:"Timestamp"`
	}
	err = json.Unmarshal(envelope.Payload, &upload)
	if err != nil || upload.Failed == nil || upload.IsVersion == nil {
		return nil, id, errors.New("invalid upload event")
	}
	if *upload.Failed || *upload.IsVersion {
		return nil, id, nil
	}
	ref := upload.FileRef
	if ref == nil || ref.GetResourceId() == nil || ref.GetResourceId().GetStorageId() == "" || ref.GetResourceId().GetSpaceId() == "" || ref.GetResourceId().GetOpaqueId() == "" {
		return nil, id, errors.New("missing upload resource reference")
	}
	if storagespace.FormatStorageID(ref.GetResourceId().GetStorageId(), ref.GetResourceId().GetSpaceId()) != spaceID {
		return nil, id, nil
	}
	if ref.GetResourceId().GetOpaqueId() != ref.GetResourceId().GetSpaceId() {
		return nil, id, errors.New("upload reference must identify the Space root")
	}
	if ref.GetPath() == "" || path.IsAbs(ref.GetPath()) || strings.ContainsRune(ref.GetPath(), '\x00') {
		return nil, id, errors.New("invalid upload path")
	}
	if slices.Contains(strings.Split(ref.GetPath(), "/"), "..") {
		return nil, id, errors.New("invalid upload path")
	}
	clean := path.Clean(ref.GetPath())
	if clean == "." {
		return nil, id, errors.New("missing upload file path")
	}
	if clean == ".space" || strings.HasPrefix(clean, ".space/") {
		return nil, id, nil
	}
	if strings.TrimSpace(id) == "" {
		return nil, id, errors.New("missing upload event ID")
	}
	ts := upload.Timestamp
	if ts == nil || ts.Seconds == nil || ts.Nanos >= 1e9 || *ts.Seconds > 253402300799 {
		return nil, id, errors.New("invalid upload timestamp")
	}
	body, err := json.Marshal(struct {
		ID      string `json:"id"`
		Type    string `json:"type"`
		SpaceID string `json:"space_id"`
		Path    string `json:"path"`
		Time    string `json:"time"`
	}{id, "file.uploaded", spaceID, ref.GetPath(), time.Unix(int64(*ts.Seconds), int64(ts.Nanos)).UTC().Format(time.RFC3339Nano)})
	return body, id, err
}
