package ci

import (
	"bytes"
	"fmt"
)

// BuildStartLiveStreamCommand builds a start live stream command (SET_CMD SRT_LV_STRM <profileNo>)
func BuildStartLiveStreamCommand(profileNo string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("SET_CMD")
	buf.WriteByte(FSP)
	buf.WriteString("SRT_LV_STRM")
	buf.WriteByte(FSP)
	buf.WriteString(profileNo)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// ParseStartLiveStreamResponse parses a start live stream response (RPL_CMD ...)
func ParseStartLiveStreamResponse(msg []byte) (*StartLiveStreamResponse, error) {
	fields := splitFields(msg)
	if len(fields) < 1 {
		return nil, fmt.Errorf("start live stream response: not enough fields")
	}
	resp := &StartLiveStreamResponse{
		Status:      fields[0],
		ReplyValues: nil,
	}
	if len(fields) > 1 {
		resp.ReplyValues = fields[1:]
	}
	return resp, nil
}

// ParseLoginRequest parses a login request message from camera
func ParseLoginRequest(msg []byte) (*LoginRequest, error) {
	// Remove SOM, REQ_LOG, FSP, ... FSP, EOM
	// According to spec, the fields are packed in fixed byte ranges, not FSP separated
	// Minimum length: 100 bytes (fields up to Reserved)
	if len(msg) < 100 {
		return nil, fmt.Errorf("login request too short")
	}
	// Find the start of the field values (after SOM, REQ_LOG, FSP)
	start := 0
	if len(msg) > 0 && msg[0] == SOM {
		start = 1
	}
	// Skip REQ_LOG (7 bytes) and FSP (1 byte)
	if len(msg) < start+8 {
		return nil, fmt.Errorf("login request: missing REQ_LOG/FSP")
	}
	start += 8
	if len(msg) < start+100 {
		return nil, fmt.Errorf("login request: not enough field data")
	}
	data := msg[start : start+100]
	return &LoginRequest{
		LoginCode:            string(data[0:3]),
		SoftwareVersion:      string(data[3:5]),
		SoftwareRevision:     string(data[5:7]),
		AudioIn:              string(data[7:8]),
		AudioOut:             string(data[8:9]),
		SensorInput:          string(data[9:10]),
		AlarmOutput:          string(data[10:11]),
		PTZSupport:           string(data[11:12]),
		MACAddress:           string(data[12:29]),
		ProductName:          string(data[29:45]),
		Model:                string(data[45:59]),
		MaxSupportedProfiles: string(data[59:60]),
		SDCardSupport:        string(data[60:61]),
		OSDSupport:           string(data[61:62]),
		ZoomSupport:          string(data[62:63]),
		FocusSupport:         string(data[63:64]),
		IrisSupport:          string(data[64:65]),
		WiFiSupport:          string(data[65:66]),
		Reserved:             string(data[66:100]),
	}, nil
}

// BuildLoginResponse builds a login response message
func BuildLoginResponse(resp *LoginResponse) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("ACK_LOG")
	buf.WriteByte(FSP)
	buf.WriteString(resp.LoginStatus)
	buf.WriteByte(FSP)
	buf.WriteString(resp.DID)
	buf.WriteByte(FSP)
	buf.WriteString(resp.PollDuration)
	buf.WriteByte(FSP)
	buf.WriteString(resp.PollInterval)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// ParseLongPollRequest parses a long poll request
func ParseLongPollRequest(msg []byte) (*LongPollRequest, error) {
	fields := splitFields(msg)
	if len(fields) < 1 {
		return nil, fmt.Errorf("long poll request: not enough fields")
	}
	return &LongPollRequest{DID: fields[0]}, nil
}

// BuildLongPollResponse builds a long poll response
func BuildLongPollResponse(resp *LongPollResponse) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("ACK_POL")
	buf.WriteByte(FSP)
	buf.WriteString(resp.Status)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// ParsePortOpenAck parses a port open ack
func ParsePortOpenAck(msg []byte) (*PortOpenAck, error) {
	fields := splitFields(msg)
	if len(fields) < 1 {
		return nil, fmt.Errorf("port open ack: not enough fields")
	}
	return &PortOpenAck{DID: fields[0]}, nil
}

func BuildIncludeAudioInLiveStreamCommand() []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("SET_CMD")
	buf.WriteByte(FSP)
	buf.WriteString("INC_LV_AUD")
	buf.WriteByte(FSP)
	buf.WriteString("0")
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// BuildPortOpenAck builds a port open ack message
func BuildPortOpenAck(ack *PortOpenAck) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("ACK_DID")
	buf.WriteByte(FSP)
	buf.WriteString(ack.DID)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// ParseStartLiveStreamRequest parses a start live stream request
func ParseStartLiveStreamRequest(msg []byte) (*StartLiveStreamRequest, error) {
	fields := splitFields(msg)
	if len(fields) < 1 {
		return nil, fmt.Errorf("start live stream request: not enough fields")
	}
	return &StartLiveStreamRequest{ProfileNo: fields[0]}, nil
}

// BuildStartLiveStreamResponse builds a start live stream response
func BuildStartLiveStreamResponse(resp *StartLiveStreamResponse) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("RPL_CMD")
	buf.WriteByte(FSP)
	buf.WriteString(resp.Status)
	for _, v := range resp.ReplyValues {
		buf.WriteByte(FSP)
		buf.WriteString(v)
	}
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// ParseStopLiveStreamRequest parses a stop live stream request
func ParseStopLiveStreamRequest(msg []byte) (*StopLiveStreamRequest, error) {
	fields := splitFields(msg)
	if len(fields) < 1 {
		return nil, fmt.Errorf("stop live stream request: not enough fields")
	}
	return &StopLiveStreamRequest{ProfileNo: fields[0]}, nil
}

// BuildStopLiveStreamResponse builds a stop live stream response
func BuildStopLiveStreamResponse(resp *StopLiveStreamResponse) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString("RPL_CMD")
	buf.WriteByte(FSP)
	buf.WriteString(resp.Status)
	for _, v := range resp.ReplyValues {
		buf.WriteByte(FSP)
		buf.WriteString(v)
	}
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

// splitFields splits a protocol message into fields, skipping SOM, command, and EOM
func splitFields(msg []byte) []string {
	// Remove SOM and EOM
	if len(msg) > 0 && msg[0] == SOM {
		msg = msg[1:]
	}
	if len(msg) > 0 && msg[len(msg)-1] == EOM {
		msg = msg[:len(msg)-1]
	}
	// Remove command (first word)
	parts := bytes.SplitN(msg, []byte{FSP}, 2)
	if len(parts) < 2 {
		return nil
	}
	fields := bytes.Split(parts[1], []byte{FSP})
	var out []string
	for _, f := range fields {
		if len(f) > 0 {
			out = append(out, string(f))
		}
	}
	return out
}
