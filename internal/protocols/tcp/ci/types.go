package ci

// Protocol special characters
const (
	SOM = byte(1)  // Start of Message
	EOM = byte(4)  // End of Message
	FSP = byte(30) // Field Separator
)

// LoginRequest represents a login request from camera to server
// Field order and sizes as per protocol spec
// All fields are strings for simplicity; parsing will handle conversion
// Reserved is 34 bytes, zero-padded
// MACAddress is 17 bytes, ProductName is 16 bytes, Model is 14 bytes
// All other fields are 1-3 bytes as per spec

type LoginRequest struct {
	LoginCode            string // 3 bytes
	SoftwareVersion      string // 2 bytes
	SoftwareRevision     string // 2 bytes
	AudioIn              string // 1 byte
	AudioOut             string // 1 byte
	SensorInput          string // 1 byte
	AlarmOutput          string // 1 byte
	PTZSupport           string // 1 byte
	MACAddress           string // 17 bytes
	ProductName          string // 16 bytes
	Model                string // 14 bytes
	MaxSupportedProfiles string // 1 byte
	SDCardSupport        string // 1 byte
	OSDSupport           string // 1 byte
	ZoomSupport          string // 1 byte
	FocusSupport         string // 1 byte
	IrisSupport          string // 1 byte
	WiFiSupport          string // 1 byte
	Reserved             string // 34 bytes
}

// LoginResponse represents a login response from server to camera
// LOGIN_STATUS, DID, PollDuration, PollInterval

type LoginResponse struct {
	LoginStatus  string // status code
	DID          string // device id
	PollDuration string // seconds
	PollInterval string // seconds
}

// LongPollRequest from camera to server

type LongPollRequest struct {
	DID string
}

// LongPollResponse from server to camera

type LongPollResponse struct {
	Status string // number of ports to open
}

// PortOpenAck from camera to server

type PortOpenAck struct {
	DID string
}

// StartLiveStreamRequest from server to camera

type StartLiveStreamRequest struct {
	ProfileNo string // 0-Main, 1-Sub, etc.
}

// StartLiveStreamResponse from camera to server

type StartLiveStreamResponse struct {
	Status      string
	ReplyValues []string // optional reply values
}

// StopLiveStreamRequest from server to camera

type StopLiveStreamRequest struct {
	ProfileNo string
}

// StopLiveStreamResponse from camera to server

type StopLiveStreamResponse struct {
	Status      string
	ReplyValues []string
}
