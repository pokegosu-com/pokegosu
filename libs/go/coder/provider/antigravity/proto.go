package antigravity

import (
	"errors"
	"time"
	"unicode/utf8"
)

// Antigravity's blobs are protobuf messages whose schema it does not publish.
// The field numbers below are the ones ccusage worked out from real
// databases; only what usage needs is read, and a field this does not know is
// skipped, so a newer Antigravity adding fields still reads.

// field is one protobuf field as it was written: a varint, or the bytes of a
// length-delimited one. Fixed-width values are kept only as a place.
type field struct {
	number uint64
	varint uint64
	bytes  []byte
	isLen  bool
	isVar  bool
}

var errProto = errors.New("not a protobuf message")

func decode(blob []byte) ([]field, error) {
	var fields []field
	for len(blob) > 0 {
		tag, err := readVarint(&blob)
		if err != nil {
			return nil, err
		}
		f := field{number: tag >> 3}
		if f.number == 0 {
			return nil, errProto
		}
		switch tag & 7 {
		case 0:
			if f.varint, err = readVarint(&blob); err != nil {
				return nil, err
			}
			f.isVar = true
		case 1:
			if len(blob) < 8 {
				return nil, errProto
			}
			blob = blob[8:]
		case 2:
			n, err := readVarint(&blob)
			if err != nil {
				return nil, err
			}
			if n > uint64(len(blob)) {
				return nil, errProto
			}
			f.bytes, blob = blob[:n], blob[n:]
			f.isLen = true
		case 5:
			if len(blob) < 4 {
				return nil, errProto
			}
			blob = blob[4:]
		default:
			return nil, errProto
		}
		fields = append(fields, f)
	}
	return fields, nil
}

func readVarint(blob *[]byte) (uint64, error) {
	var v uint64
	for i := 0; i < 10; i++ {
		if len(*blob) == 0 {
			return 0, errProto
		}
		b := (*blob)[0]
		*blob = (*blob)[1:]
		if i == 9 && b > 1 {
			return 0, errProto
		}
		v |= uint64(b&0x7f) << (7 * i)
		if b&0x80 == 0 {
			return v, nil
		}
	}
	return 0, errProto
}

// varintOf is the field's last value, as protobuf reads a repeated scalar.
func varintOf(fields []field, number uint64) (uint64, bool) {
	for i := len(fields) - 1; i >= 0; i-- {
		if fields[i].number == number && fields[i].isVar {
			return fields[i].varint, true
		}
	}
	return 0, false
}

// bytesOf is the field's first message.
func bytesOf(fields []field, number uint64) ([]byte, bool) {
	for _, f := range fields {
		if f.number == number && f.isLen {
			return f.bytes, true
		}
	}
	return nil, false
}

func allBytesOf(fields []field, number uint64) [][]byte {
	var out [][]byte
	for _, f := range fields {
		if f.number == number && f.isLen {
			out = append(out, f.bytes)
		}
	}
	return out
}

// textOf is the field's last string, or empty when it is blank or not text.
func textOf(fields []field, number uint64) string {
	for i := len(fields) - 1; i >= 0; i-- {
		f := fields[i]
		if f.number != number || !f.isLen {
			continue
		}
		if !utf8.Valid(f.bytes) {
			return ""
		}
		for _, c := range f.bytes {
			if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
				return string(f.bytes)
			}
		}
		return ""
	}
	return ""
}

// modelUsage is what one model call spent, with the ids that say whether two
// copies of it are one call.
type modelUsage struct {
	modelID            uint64
	input              uint64
	totalOutput        uint64
	cacheCreation      uint64
	cacheRead          uint64
	reasoning          uint64
	visibleOutput      uint64
	messageID          string
	responseID         string
	providerAssignedID string
}

func parseModelUsage(blob []byte) (modelUsage, error) {
	fields, err := decode(blob)
	if err != nil {
		return modelUsage{}, err
	}
	get := func(n uint64) uint64 { v, _ := varintOf(fields, n); return v }
	return modelUsage{
		modelID:            get(1),
		input:              get(2),
		totalOutput:        get(3),
		cacheCreation:      get(4),
		cacheRead:          get(5),
		reasoning:          get(9),
		visibleOutput:      get(10),
		messageID:          textOf(fields, 7),
		responseID:         textOf(fields, 11),
		providerAssignedID: textOf(fields, 12),
	}, nil
}

func (u modelUsage) spent() bool {
	return u.input > 0 || u.totalOutput > 0 || u.cacheCreation > 0 || u.cacheRead > 0 ||
		u.reasoning > 0 || u.visibleOutput > 0
}

// identities are the ids the call is known by, best first.
func (u modelUsage) identities() []string {
	var ids []string
	if u.responseID != "" {
		ids = append(ids, "response:"+u.responseID)
	}
	if u.providerAssignedID != "" {
		ids = append(ids, "provider:"+u.providerAssignedID)
	}
	if u.messageID != "" {
		ids = append(ids, "message:"+u.messageID)
	}
	return ids
}

// mirrors says whether u is primary written again: the same numbers, under
// none but primary's ids.
func (u modelUsage) mirrors(primary modelUsage) bool {
	a, b := u, primary
	a.messageID, a.responseID, a.providerAssignedID = "", "", ""
	b.messageID, b.responseID, b.providerAssignedID = "", "", ""
	if a != b {
		return false
	}
	have := map[string]bool{}
	for _, id := range primary.identities() {
		have[id] = true
	}
	for _, id := range u.identities() {
		if !have[id] {
			return false
		}
	}
	return true
}

// metadata is what a gen_metadata or steps row says about usage.
type metadata struct {
	usage   *modelUsage
	retries []modelUsage
	at      time.Time

	// steps are the steps a generation row belongs to, which is how it is
	// matched with the steps table's copy of the same call.
	steps []int64
}

// parseGeneration reads a gen_metadata row: a GeneratorMetadata whose field 1
// is the chat model call.
func parseGeneration(blob []byte) (metadata, error) {
	root, err := decode(blob)
	if err != nil {
		return metadata{}, err
	}
	chat, ok := bytesOf(root, 1)
	if !ok {
		return metadata{}, errProto
	}
	fields, err := decode(chat)
	if err != nil {
		return metadata{}, err
	}
	m, err := usageAndRetries(fields, 4, 17)
	if err != nil {
		return metadata{}, err
	}
	if info, ok := bytesOf(fields, 9); ok {
		infoFields, err := decode(info)
		if err != nil {
			return metadata{}, err
		}
		if ts, ok := bytesOf(infoFields, 4); ok {
			if m.at, err = parseTimestamp(ts); err != nil {
				return metadata{}, err
			}
		}
	}
	m.steps = stepIndices(root)
	return m, nil
}

// parseStep reads a steps row's metadata.
func parseStep(blob []byte) (metadata, error) {
	fields, err := decode(blob)
	if err != nil {
		return metadata{}, err
	}
	m, err := usageAndRetries(fields, 9, 28)
	if err != nil {
		return metadata{}, err
	}
	ts, ok := bytesOf(fields, 8)
	if !ok {
		ts, ok = bytesOf(fields, 1)
	}
	if ok {
		if m.at, err = parseTimestamp(ts); err != nil {
			return metadata{}, err
		}
	}
	return m, nil
}

// usageAndRetries reads a call's usage and its retries' usage.
//
// Antigravity's list of retries repeats the attempt that succeeded, so one
// copy of the primary usage is dropped from it; a retry that really happened
// spent tokens of its own and stays.
func usageAndRetries(fields []field, usageField, retryField uint64) (metadata, error) {
	var m metadata
	if blob, ok := bytesOf(fields, usageField); ok {
		u, err := parseModelUsage(blob)
		if err != nil {
			return m, err
		}
		m.usage = &u
	}
	for _, blob := range allBytesOf(fields, retryField) {
		retry, err := decode(blob)
		if err != nil {
			return m, err
		}
		if inner, ok := bytesOf(retry, 2); ok {
			u, err := parseModelUsage(inner)
			if err != nil {
				return m, err
			}
			m.retries = append(m.retries, u)
		}
	}
	if m.usage != nil {
		for i, r := range m.retries {
			if r.mirrors(*m.usage) {
				m.retries = append(m.retries[:i], m.retries[i+1:]...)
				break
			}
		}
	}
	return m, nil
}

// stepIndices reads field 2 of a GeneratorMetadata, packed or not.
func stepIndices(root []field) []int64 {
	var out []int64
	for _, f := range root {
		if f.number != 2 {
			continue
		}
		if f.isVar {
			if f.varint <= 1<<63-1 {
				out = append(out, int64(f.varint))
			}
			continue
		}
		packed := f.bytes
		for len(packed) > 0 {
			v, err := readVarint(&packed)
			if err != nil || v > 1<<63-1 {
				break
			}
			out = append(out, int64(v))
		}
	}
	return out
}

// parseTrajectory reads the time a conversation's trajectory began, the date
// of last resort for a call that carries none.
func parseTrajectory(blob []byte) (time.Time, error) {
	fields, err := decode(blob)
	if err != nil {
		return time.Time{}, err
	}
	ts, ok := bytesOf(fields, 2)
	if !ok {
		return time.Time{}, nil
	}
	return parseTimestamp(ts)
}

// parseTimestamp reads a google.protobuf.Timestamp. Zero seconds is no time.
func parseTimestamp(blob []byte) (time.Time, error) {
	fields, err := decode(blob)
	if err != nil {
		return time.Time{}, err
	}
	seconds, _ := varintOf(fields, 1)
	if seconds == 0 || seconds > 1<<62 {
		return time.Time{}, nil
	}
	nanos, _ := varintOf(fields, 2)
	nanos = min(nanos, 999_999_999)
	// Milliseconds, as ccusage keeps them, so the two land on the same
	// instant and the same hour.
	return time.Unix(int64(seconds), int64(nanos/1e6*1e6)).UTC(), nil
}
