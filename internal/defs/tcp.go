package defs

import (
	"time"

	"github.com/google/uuid"
)

// APITCPConnState is the state of a TCP connection.
type APITCPConnState string

// states.
const (
	APITCPConnStateInitial    APITCPConnState = "initial"
	APITCPConnStatePublishing APITCPConnState = "publishing"
)

// APITCPConn represents a TCP connection in the API.
type APITCPConn struct {
	ID            uuid.UUID       `json:"id"`
	Created       time.Time       `json:"created"`
	RemoteAddr    string          `json:"remoteAddr"`
	BytesReceived uint64          `json:"bytesReceived"`
	State         APITCPConnState `json:"state"`
	Path          string          `json:"path"`
}

// APITCPConnList represents a list of TCP connections in the API.
type APITCPConnList struct {
	ItemCount int           `json:"itemCount"`
	PageCount int           `json:"pageCount"`
	Items     []*APITCPConn `json:"items"`
}

// APITCPServer is implemented by a TCP server.
type APITCPServer interface {
	APIConnsList() (*APITCPConnList, error)
	APIConnsGet(uuid.UUID) (*APITCPConn, error)
	APIConnsKick(uuid.UUID) error
}
