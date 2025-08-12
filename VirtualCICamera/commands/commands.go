package commands

import (
	"bytes"
	"fmt"
	"strings"
)

// CI Protocol constants
const (
	SOM = byte(1)
	EOM = byte(4)
	FSP = byte(30)
)

const (
	REG_LOG       = "REG_LOG"
	ACK_LOG       = "ACK_LOG"
	REQ_POLL      = "REQ_POLL"
	ACK_POLL      = "ACK_POLL"
	ACK_DID       = "ACK_DID"
	SET_CMD       = "SET_CMD"
	RPL_CMD       = "RPL_CMD"
	SRT_LV_STRM   = "SRT_LV_STRM"
	STP_LV_STRM   = "STP_LV_STRM"
	GET_DATE_TIME = "GET_DATE_TIME"
	SET_DATE_TIME = "SET_DATE_TIME"
	INC_LV_AUD    = "INC_LV_AUD"
)

type Command struct {
	Name string
	Args []string
}

// Login Request and Response
func BuildLoginRequest(mac, product, model string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString(REG_LOG)
	buf.WriteByte(FSP)
	fields := []string{
		"001", "02", "13", "1", "1", "1", "1", "1", // login fields
		mac,
		product,
		model,
		"4", "1", "1", "1", "1", "1", "1", "1", // flags
		strings.Repeat("0", 34), // reserved
	}
	for _, f := range fields {
		buf.WriteString(f)
		// buf.WriteByte(FSP)
	}
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

func ParseLoginResponse(resp []byte) (int, string, int, int) {
	// Example: SOM ACK_LOG FSP LOGIN_STATUS FSP DID FSP ... EOM
	parts := bytes.Split(resp, []byte{FSP})
	if len(parts) < 5 {
		return -1, "", -1, -1
	}
	status := string(parts[1])
	did := string(parts[2])
	var statusInt int
	fmt.Sscanf(status, "%d", &statusInt)
	var pollDuration, pollInterval int
	fmt.Sscanf(string(parts[3]), "%d", &pollDuration)
	fmt.Sscanf(string(parts[4]), "%d", &pollInterval)
	return statusInt, did, pollDuration, pollInterval
}

// Poll Request and Response
func BuildPollRequest(did string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString(REQ_POLL)
	buf.WriteByte(FSP)
	buf.WriteString(did)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

func ParsePollResponse(resp []byte) int {
	// Example: SOM ACK_POLL FSP STATUS FSP EOM
	parts := bytes.Split(resp, []byte{FSP})
	if len(parts) < 2 {
		return -1
	}
	status := string(parts[1])
	var statusInt int
	fmt.Sscanf(status, "%d", &statusInt)
	return statusInt
}

// Acknowledge DID
func BuildAckDid(did string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString(ACK_DID)
	buf.WriteByte(FSP)
	buf.WriteString(did)
	buf.WriteByte(FSP)
	buf.WriteByte(EOM)
	return buf.Bytes()
}

func ParseCommand(data []byte) Command {
	// Example: SOM SET_CMD FSP CMDNAME FSP CMD_VALUE1 FSP ... EOM
	parts := bytes.Split(data, []byte{FSP})
	if len(parts) < 2 {
		return Command{"", nil}
	}
	name := string(parts[1])
	var args []string
	for i := 2; i < len(parts)-1; i++ {
		args = append(args, string(parts[i]))
	}
	return Command{name, args}
}
func BuildCommandResponse(cmdName string, values ...string) []byte {
	var buf bytes.Buffer
	buf.WriteByte(SOM)
	buf.WriteString(RPL_CMD)
	buf.WriteByte(FSP)
	buf.WriteString(cmdName)

	if values[0] != "" {
		for _, v := range values {
			buf.WriteByte(FSP)
			buf.WriteString(v)
		}
	}
	buf.WriteByte(EOM)
	return buf.Bytes()
}
