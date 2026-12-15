package cursorproto

import (
	"fmt"

	"google.golang.org/protobuf/encoding/protowire"
)

// DecodeBidiRequestID reads aiserver.v1.BidiRequestId{request_id=1} from a
// unary or enveloped request body.
func DecodeBidiRequestID(body []byte) (string, error) {
	payload, err := UnaryPayload(body)
	if err != nil {
		return "", err
	}
	for len(payload) > 0 {
		num, typ, n := protowire.ConsumeTag(payload)
		if n < 0 {
			return "", fmt.Errorf("BidiRequestId: malformed tag")
		}
		payload = payload[n:]
		if num == 1 && typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(payload)
			if m < 0 {
				return "", fmt.Errorf("BidiRequestId: malformed request_id")
			}
			return string(v), nil
		}
		m := protowire.ConsumeFieldValue(num, typ, payload)
		if m < 0 {
			return "", fmt.Errorf("BidiRequestId: malformed field")
		}
		payload = payload[m:]
	}
	return "", nil
}
