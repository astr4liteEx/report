package sdk

import (
	"io"
	"iter"

	"github.com/astr4liteEx/chainkit/record"
)

// MaxLine is the longest JSON Lines record, in bytes.
const MaxLine = record.MaxLine

// Rec, LineError and Records are the shared reader: it yields each record
// with its original bytes and keeps reading after a malformed line. A sink
// or renderer must consume the whole stream and pass every problem on
// before deciding whether to act.
type (
	Rec       = record.Rec
	LineError = record.LineError
)

// Records reads a JSON Lines stream.
func Records(r io.Reader) iter.Seq2[Rec, error] { return record.Records(r) }

// SetMember changes one member of a record without rewriting the rest.
func SetMember(raw []byte, name string, value any) ([]byte, error) {
	return record.SetMember(raw, name, value)
}

// Emit writes v as one deterministic JSON line. For this package's record
// types it sets the kind and current schema version; forwarded records are
// written from their raw bytes instead.
func Emit(w io.Writer, v any) error { return record.Emit(w, v) }
