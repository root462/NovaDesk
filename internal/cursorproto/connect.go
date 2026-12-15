// Package cursorproto holds Cursor's wire formats: the generated agent
// protocol types, Connect envelope framing, and minimal aiserver messages.
package cursorproto

import (
	"encoding/binary"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"
)

// EndStreamFlag marks the terminal frame of a Connect stream.
const EndStreamFlag = 0x02

// EncodeMessage wraps a protobuf message in a Connect unary envelope.
func EncodeMessage(message proto.Message) ([]byte, error) {
	payload, err := proto.Marshal(message)
	if err != nil {
		return nil, err
	}
	return EncodeEnvelope(0, payload), nil
}

// EncodeEnvelope builds one Connect frame: a flag byte, a big-endian
// 32-bit length, then the payload.
func EncodeEnvelope(flags byte, payload []byte) []byte {
	out := make([]byte, 5+len(payload))
	out[0] = flags
	binary.BigEndian.PutUint32(out[1:5], uint32(len(payload)))
	copy(out[5:], payload)
	return out
}

// EndStream is the terminal frame of a successful Connect stream.
func EncodeEndStream() []byte { return EncodeEnvelope(EndStreamFlag, []byte("{}")) }

// EncodeErrorEndStream builds a terminal frame carrying a Connect error.
// Stream clients ignore non-200 JSON bodies, so errors travel in-band.
func EncodeErrorEndStream(code, message string) []byte {
	payload := fmt.Sprintf(`{"error":{"code":%q,"message":%q}}`, code, message)
	return EncodeEnvelope(EndStreamFlag, []byte(payload))
}

// DecodeUnary decodes a unary request body that may or may not carry a
// Connect envelope, mirroring Cursor's tolerant clients and servers.
func DecodeUnary(body []byte, message proto.Message) error {
	payload, err := UnaryPayload(body)
	if err != nil {
		return err
	}
	return proto.Unmarshal(payload, message)
}

// UnaryPayload strips a Connect envelope when present. Compressed or
// terminal frames are rejected rather than misread as protobuf.
func UnaryPayload(body []byte) ([]byte, error) {
	if len(body) >= 5 {
		flags := body[0]
		length := int(binary.BigEndian.Uint32(body[1:5]))
		if length == len(body)-5 {
			if flags&EndStreamFlag != 0 {
				return nil, errors.New("connect: terminal frame in unary body")
			}
			if flags != 0 {
				return nil, fmt.Errorf("connect: unsupported frame flags %#x", flags)
			}
			return body[5:], nil
		}
	}
	return body, nil
}

// Frame is one Connect envelope or stream payload.
type Frame struct {
	Flags   byte
	Payload []byte
}

// DecodeFrames splits a body into Connect frames.
func DecodeFrames(body []byte) ([]Frame, error) {
	var frames []Frame
	for len(body) > 0 {
		if len(body) < 5 {
			return nil, errors.New("connect: truncated envelope")
		}
		flags := body[0]
		length := int(binary.BigEndian.Uint32(body[1:5]))
		body = body[5:]
		if len(body) < length {
			return nil, errors.New("connect: truncated payload")
		}
		frames = append(frames, Frame{Flags: flags, Payload: body[:length]})
		body = body[length:]
	}
	return frames, nil
}
