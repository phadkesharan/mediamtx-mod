package tcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/mediamtx/internal/conf"
	"github.com/bluenviron/mediamtx/internal/defs"
	"github.com/bluenviron/mediamtx/internal/externalcmd"
	"github.com/bluenviron/mediamtx/internal/hooks"
	"github.com/bluenviron/mediamtx/internal/logger"
	"github.com/bluenviron/mediamtx/internal/protocols/tcp"
	"github.com/bluenviron/mediamtx/internal/stream"
)

type connState int

const (
	connStateInitial connState = iota + 1
	connStatePublishing
)

type conn struct {
	parentCtx           context.Context
	isTLS               bool
	readTimeout         conf.Duration
	writeTimeout        conf.Duration
	runOnConnect        string
	runOnConnectRestart bool
	runOnDisconnect     string
	wg                  *sync.WaitGroup
	nconn               net.Conn
	externalCmdPool     *externalcmd.Pool
	pathManager         serverPathManager
	parent              *Server

	ctx       context.Context
	ctxCancel func()
	uuid      uuid.UUID
	created   time.Time
	mutex     sync.RWMutex
	state     connState
	pathName  string
	query     string

	// TCP protocol specific fields
	mediaParser   *tcp.MediaParser
	bytesReceived uint64
}

func (c *conn) initialize() {
	c.ctx, c.ctxCancel = context.WithCancel(c.parentCtx)

	c.uuid = uuid.New()
	c.created = time.Now()
	c.state = connStateInitial

	c.parent.Log(logger.Info, "opened")

	c.wg.Add(1)
	go c.run()
}

func (c *conn) Close() {
	c.ctxCancel()
}

func (c *conn) remoteAddr() net.Addr {
	return c.nconn.RemoteAddr()
}

// Log implements logger.Writer.
func (c *conn) Log(level logger.Level, format string, args ...interface{}) {
	c.parent.Log(level, "[conn %v] "+format, append([]interface{}{c.nconn.RemoteAddr()}, args...)...)
}

func (c *conn) ip() net.IP {
	return c.nconn.RemoteAddr().(*net.TCPAddr).IP
}

func (c *conn) run() {
	defer c.wg.Done()

	onDisconnectHook := hooks.OnConnect(hooks.OnConnectParams{
		Logger:              c,
		ExternalCmdPool:     c.externalCmdPool,
		RunOnConnect:        c.runOnConnect,
		RunOnConnectRestart: c.runOnConnectRestart,
		RunOnDisconnect:     c.runOnDisconnect,
		Desc:                c.APIReaderDescribe(),
	})
	defer onDisconnectHook()

	err := c.runInner()

	c.ctxCancel()

	c.parent.closeConn(c)

	c.parent.Log(logger.Info, "closed: %v", err)
}

func (c *conn) runInner() error {
	readerErr := make(chan error)
	go func() {
		readerErr <- c.runReader()
	}()

	select {
	case err := <-readerErr:
		c.nconn.Close()
		return err

	case <-c.ctx.Done():
		c.nconn.Close()
		<-readerErr
		return errors.New("terminated")
	}
}

func (c *conn) runReader() error {
	// Set read and write deadlines
	c.nconn.SetReadDeadline(time.Now().Add(time.Duration(c.readTimeout)))
	c.nconn.SetWriteDeadline(time.Now().Add(time.Duration(c.writeTimeout)))

	// Main frame reading loop
	for {
		// Reset read deadline for each frame
		c.nconn.SetReadDeadline(time.Now().Add(time.Duration(c.readTimeout)))

		// Read frame header
		header, err := c.readFrameHeader()
		if err != nil {
			return fmt.Errorf("error reading frame header: %w", err)
		}

		// Read media frame
		frameData, err := c.readMediaFrame(header)
		if err != nil {
			return fmt.Errorf("error reading media frame: %w", err)
		}

		// Process the frame (will be implemented in the next task)
		err = c.processFrame(header, frameData)
		if err != nil {
			c.parent.Log(logger.Warn, "error processing frame: %v", err)
			// Continue reading frames even if processing fails
		}

		// Update bytes received counter
		c.mutex.Lock()
		c.bytesReceived += uint64(tcp.FrameHeaderSize + header.MediaFrmLen)
		c.mutex.Unlock()
	}
}

// readFrameHeader reads and validates a frame header from the connection
func (c *conn) readFrameHeader() (*tcp.FrameHeader, error) {
	header, err := tcp.ParseFrameHeader(c.nconn)
	if err != nil {
		return nil, err
	}

	// Validate the frame header
	err = c.validateFrameHeader(header)
	if err != nil {
		return nil, err
	}

	return header, nil
}

// validateFrameHeader validates a frame header
func (c *conn) validateFrameHeader(header *tcp.FrameHeader) error {
	// Validate the frame header using the default magic code
	err := header.Validate(tcp.DefaultMagicCode)
	if err != nil {
		return err
	}

	// Additional validation can be added here if needed
	// For example, checking maximum frame size, supported codecs, etc.

	return nil
}

// readMediaFrame reads the media frame data based on the header
func (c *conn) readMediaFrame(header *tcp.FrameHeader) ([]byte, error) {
	// Read the media frame data
	frameData, err := tcp.ReadMediaFrame(c.nconn, header)
	if err != nil {
		return nil, err
	}

	return frameData, nil
}

// processFrame processes a media frame using the TCP protocol parser
func (c *conn) processFrame(header *tcp.FrameHeader, frameData []byte) error {
	// Initialize the media parser if it doesn't exist yet
	if c.mediaParser == nil {
		c.mediaParser = tcp.NewMediaParser(header.CodecType)
		c.parent.Log(logger.Debug, "initialized media parser for codec: %s", header.GetCodecName())
	}

	// Parse the frame to extract NAL units
	// nals, err := c.mediaParser.ParseFrame(frameData, header.FrmType)

	nals, err := c.mediaParser.ProcessFrame(header, frameData)

	if err != nil {
		return fmt.Errorf("error parsing frame: %w", err)
	}

	// Log information about the parsed frame
	c.parent.Log(logger.Debug, "parsed %s frame, type: %d, extracted %d NAL units",
		header.GetCodecName(), header.FrmType, len(nals))

	// Check if we have a key frame (I-frame)
	if header.IsKeyFrame() {
		c.parent.Log(logger.Debug, "received key frame with %d NAL units", len(nals))
	}

	// Process the NAL units (will be implemented in the next task)
	err = c.processNALUnits(header, nals)
	if err != nil {
		return fmt.Errorf("error processing NAL units: %w", err)
	}

	return nil
}

// processNALUnits processes the extracted NAL units and converts them to MediaMTX streams
func (c *conn) processNALUnits(header *tcp.FrameHeader, nals []tcp.NalUnit) error {
	// Count key NALs (SPS, PPS, IDR, etc.)
	keyNALs := 0
	for _, nal := range nals {
		if nal.IsKeyNal {
			keyNALs++
		}
	}

	c.parent.Log(logger.Debug, "processing %d NAL units (%d key NALs)", len(nals), keyNALs)

	// Check if we have complete parameters
	if c.mediaParser.HasParameters() {
		params := c.mediaParser.GetVideoParameters()
		c.parent.Log(logger.Debug, "video parameters: %dx%d, codec: %s",
			params.Width, params.Height,
			func() string {
				if params.IsH265 {
					return "H265"
				}
				return "H264"
			}())

		// If we're in the initial state and have parameters, start publishing
		if c.state == connStateInitial {
			err := c.startPublishing(header.CameraSeqNo)
			if err != nil {
				return fmt.Errorf("error starting publishing: %w", err)
			}
		}
	}

	return nil
}

// startPublishing starts publishing the stream to the path manager
func (c *conn) startPublishing(streamIdentifier uint16) error {
	// Generate a default path name based on the connection ID if not set
	if c.pathName == "" {
		c.pathName = "tcp_" + strconv.Itoa(int(streamIdentifier))
	}

	c.parent.Log(logger.Info, "starting publishing to path '%s'", c.pathName)

	// Add publisher to path manager
	path, err := c.pathManager.AddPublisher(defs.PathAddPublisherReq{
		Author: c,
		AccessRequest: defs.PathAccessRequest{
			Name:    c.pathName,
			Query:   c.query,
			Publish: true,
			IP:      c.ip(),
			ID:      &c.uuid,
		},
	})
	if err != nil {
		return fmt.Errorf("error adding publisher: %w", err)
	}

	// Create a stream pointer that will be populated by ToStream
	var stream *stream.Stream

	// Convert TCP stream to MediaMTX stream
	medias, err := tcp.ToStream(tcp.ToStreamParams{
		MediaParser: c.mediaParser,
		Stream:      &stream,
	})
	if err != nil {
		path.RemovePublisher(defs.PathRemovePublisherReq{Author: c})
		return fmt.Errorf("error converting to stream: %w", err)
	}

	// Start publisher with the stream
	stream, err = path.StartPublisher(defs.PathStartPublisherReq{
		Author:             c,
		Desc:               &description.Session{Medias: medias},
		GenerateRTPPackets: true,
	})
	if err != nil {
		path.RemovePublisher(defs.PathRemovePublisherReq{Author: c})
		return fmt.Errorf("error starting publisher: %w", err)
	}

	c.mutex.Lock()
	c.state = connStatePublishing
	c.mutex.Unlock()

	c.parent.Log(logger.Info, "publishing to path '%s'", c.pathName)

	return nil
}

// APIReaderDescribe implements reader.
func (c *conn) APIReaderDescribe() defs.APIPathSourceOrReader {
	return defs.APIPathSourceOrReader{
		Type: func() string {
			if c.isTLS {
				return "tcpsConn"
			}
			return "tcpConn"
		}(),
		ID: c.uuid.String(),
	}
}

// APISourceDescribe implements source.
func (c *conn) APISourceDescribe() defs.APIPathSourceOrReader {
	return c.APIReaderDescribe()
}

func (c *conn) apiItem() *defs.APITCPConn {
	c.mutex.RLock()
	defer c.mutex.RUnlock()

	return &defs.APITCPConn{
		ID:            c.uuid,
		Created:       c.created,
		RemoteAddr:    c.remoteAddr().String(),
		BytesReceived: c.bytesReceived,
		State: func() defs.APITCPConnState {
			switch c.state {
			case connStatePublishing:
				return defs.APITCPConnStatePublishing
			default:
				return defs.APITCPConnStateInitial
			}
		}(),
		Path: c.pathName,
	}
}
