package gen

import (
	"bytes"
	"encoding/json"
)

// Ignoring a misspelled field can broaden a query, move works to the front
// of a list, or apply only half a progress update. Decode these commands strictly.
func decodeCommand(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

func (v *PlayedUpdate) UnmarshalJSON(data []byte) error {
	type body PlayedUpdate
	return decodeCommand(data, (*body)(v))
}

func (v *OfflineProgress) UnmarshalJSON(data []byte) error {
	type body OfflineProgress
	return decodeCommand(data, (*body)(v))
}

func (v *ListReorder) UnmarshalJSON(data []byte) error {
	type body ListReorder
	return decodeCommand(data, (*body)(v))
}

func (v *WorkQueryRequest) UnmarshalJSON(data []byte) error {
	type body WorkQueryRequest
	return decodeCommand(data, (*body)(v))
}
