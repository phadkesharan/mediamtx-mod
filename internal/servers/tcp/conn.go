package tcp

import (
	"context"
	"errors"
	"fmt"
	"net"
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
	ci "github.com/bluenviron/mediamtx/internal/protocols/tcp/ci"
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
	mediaParser   *tcp.MediaParser // common parser for both audio and video
	bytesReceived uint64
	currentDID    string // tracks the DID for this connection
	isVideoConn   bool   // true if this is the video connection for the DID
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

	// Clean up DID tracking if this was a video connection
	if c.currentDID != "" && c.isVideoConn {
		c.parent.unregisterDID(c.currentDID)
	}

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
	buf := make([]byte, 1024)

	// Determine connection type by reading first message
	n, err := c.nconn.Read(buf)
	if err != nil {
		return fmt.Errorf("error reading first message: %w", err)
	}
	if n < 2 {
		return fmt.Errorf("received too short first message")
	}

	msg := buf[:n]
	if msg[0] != ci.SOM {
		return fmt.Errorf("message does not start with SOM")
	}

	// Find command code (between SOM and first FSP)
	fspIdx := -1
	for i := 1; i < len(msg); i++ {
		if msg[i] == ci.FSP {
			fspIdx = i
			break
		}
	}
	if fspIdx == -1 {
		return fmt.Errorf("no FSP found in message")
	}

	cmd := string(msg[1:fspIdx])

	// Route to appropriate handler based on first command
	switch cmd {
	case "REG_LOG":
		// This is a control connection - handle login and polling
		return c.runControlLoop(buf, n)
	case "ACK_DID":
		// This is a media connection - handle media data
		return c.runMediaLoop(buf, n)
	default:
		return fmt.Errorf("unexpected first command: %s", cmd)
	}
}

// runControlLoop handles control messages (REG_LOG, REQ_POLL)
func (c *conn) runControlLoop(buf []byte, firstMsgLen int) error {
	c.parent.Log(logger.Info, "starting control connection loop")

	// Process the first message (REG_LOG)
	err := c.processControlMessage(buf[:firstMsgLen])
	if err != nil {
		return fmt.Errorf("error processing first control message: %w", err)
	}

	// Continue processing control messages
	for {
		n, err := c.nconn.Read(buf)
		if err != nil {
			return fmt.Errorf("error reading control message: %w", err)
		}
		if n < 2 {
			c.parent.Log(logger.Warn, "received too short control message")
			continue
		}

		err = c.processControlMessage(buf[:n])
		if err != nil {
			c.parent.Log(logger.Warn, "error processing control message: %v", err)
			continue
		}
	}
}

// runMediaLoop handles media connection (ACK_DID, START_LIVE_STREAM, media data)
func (c *conn) runMediaLoop(buf []byte, firstMsgLen int) error {
	c.parent.Log(logger.Info, "starting media connection loop")

	// Process the first message (ACK_DID)
	portAck, err := ci.ParsePortOpenAck(buf[:firstMsgLen])
	if err != nil {
		return fmt.Errorf("failed to parse PortOpenAck: %w", err)
	}
	c.parent.Log(logger.Info, "received PortOpenAck: %+v", portAck)

	// Store the DID for this connection
	c.currentDID = portAck.DID

	// Determine if this is the first or second ACK_DID connection based on DID tracking
	isAudioConnection := c.isAudioConnection(portAck.DID)

	if isAudioConnection {
		// This is the second ACK_DID for audio from the same DID
		c.isVideoConn = false
		return c.handleAudioConnection(buf)
	} else {
		// This is the first ACK_DID for video/main stream - register the DID
		c.isVideoConn = true
		c.parent.registerDID(portAck.DID)
		return c.handleVideoConnection(buf)
	}
}

// isAudioConnection determines if this is an audio connection based on DID tracking
func (c *conn) isAudioConnection(did string) bool {
	// Check if this DID already has an active video connection
	// If it does, this is the second connection (audio connection) from the same DID
	return c.parent.isDIDRegistered(did)
}

// handleVideoConnection handles the main video stream connection
func (c *conn) handleVideoConnection(buf []byte) error {
	c.parent.Log(logger.Info, "handling video connection")

	// Send START_LIVE_STREAM command
	startCmd := ci.BuildStartLiveStreamCommand("0")
	_, err := c.nconn.Write(startCmd)
	if err != nil {
		return fmt.Errorf("failed to send Start Live Stream command: %w", err)
	}
	c.parent.Log(logger.Info, "sent Start Live Stream command")

	// Read START_LIVE_STREAM response
	n, err := c.nconn.Read(buf)
	if err != nil {
		return fmt.Errorf("error reading Start Live Stream response: %w", err)
	}

	startLiveStreamResponse, err := ci.ParseStartLiveStreamResponse(buf[:n])
	if err != nil {
		return fmt.Errorf("failed to parse Start Live Stream response: %w", err)
	}
	c.parent.Log(logger.Info, "received Start Live Stream response Status: %+v", startLiveStreamResponse.Status)

	// Now handle media data frames
	c.parent.Log(logger.Info, "starting video media data processing")

	return c.runMediaDataLoop(c.nconn)
}

// handleAudioConnection handles the audio stream connection
func (c *conn) handleAudioConnection(buf []byte) error {
	c.parent.Log(logger.Info, "handling audio connection")

	// Send INCLUDE_AUDIO_IN_LIVE_STREAM command
	audioCmd := ci.BuildIncludeAudioInLiveStreamCommand()
	_, err := c.nconn.Write(audioCmd)
	if err != nil {
		return fmt.Errorf("failed to send Include Audio In Live Stream command: %w", err)
	}
	c.parent.Log(logger.Info, "sent Include Audio In Live Stream command")

	// Read INCLUDE_AUDIO_IN_LIVE_STREAM response
	n, err := c.nconn.Read(buf)
	if err != nil {
		return fmt.Errorf("error reading Include Audio In Live Stream response: %w", err)
	}

	audioResponse, err := ci.ParseStartLiveStreamResponse(buf[:n]) // Reuse the same parser as it has the same format
	if err != nil {
		return fmt.Errorf("failed to parse Include Audio In Live Stream response: %w", err)
	}
	c.parent.Log(logger.Info, "received Include Audio In Live Stream response Status: %+v", audioResponse.Status)

	// Now handle audio media data frames
	c.parent.Log(logger.Info, "starting audio media data processing")

	return c.runMediaDataLoop(c.nconn)
}

// processControlMessage processes individual control messages
func (c *conn) processControlMessage(msg []byte) error {
	if msg[0] != ci.SOM {
		return fmt.Errorf("message does not start with SOM")
	}

	// Find command code
	fspIdx := -1
	for i := 1; i < len(msg); i++ {
		if msg[i] == ci.FSP {
			fspIdx = i
			break
		}
	}
	if fspIdx == -1 {
		return fmt.Errorf("no FSP found in message")
	}

	cmd := string(msg[1:fspIdx])
	switch cmd {
	case "REG_LOG":
		loginReq, err := ci.ParseLoginRequest(msg)
		if err != nil {
			return fmt.Errorf("failed to parse LoginRequest: %w", err)
		}
		c.parent.Log(logger.Debug, "received LoginRequest: %+v", loginReq)

		loginResp := &ci.LoginResponse{
			LoginStatus:  "0",  // success
			DID:          "1",  // device ID
			PollDuration: "30", // seconds
			PollInterval: "5",  // seconds
		}
		respBytes := ci.BuildLoginResponse(loginResp)
		_, err = c.nconn.Write(respBytes)
		if err != nil {
			return fmt.Errorf("error sending login response: %w", err)
		}
		c.parent.Log(logger.Info, "sent LoginResponse")

	case "REQ_POLL":
		pollReq, err := ci.ParseLongPollRequest(msg)
		if err != nil {
			return fmt.Errorf("failed to parse LongPollRequest: %w", err)
		}
		c.parent.Log(logger.Debug, "received LongPollRequest: %+v", pollReq)

		// Send Status: "1" only for the first REQ_POLL, then send Status: "0" for subsequent polls
		var status string
		if c.state == connStateInitial {
			// status = "1"
			status = "2"
			c.mutex.Lock()
			c.state = connStatePublishing // Mark that we've sent status: "1"
			c.mutex.Unlock()
		} else {
			status = "0"
		}
		pollResp := &ci.LongPollResponse{Status: status}
		resp := ci.BuildLongPollResponse(pollResp)
		_, err = c.nconn.Write(resp)
		if err != nil {
			return fmt.Errorf("error sending poll response: %w", err)
		}
		c.parent.Log(logger.Debug, "sent LongPollResponse")

	default:
		return fmt.Errorf("unknown control command: %s", cmd)
	}

	return nil
}

// readFrameHeader reads and validates a frame header from the given connection
func (c *conn) readFrameHeader(conn net.Conn) (*tcp.FrameHeader, error) {
	header, err := tcp.ParseFrameHeader(conn)
	if err != nil {
		return nil, err
	}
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

// readMediaFrame reads the media frame data based on the header from the given connection
func (c *conn) readMediaFrame(conn net.Conn, header *tcp.FrameHeader) ([]byte, error) {
	frameData, err := tcp.ReadMediaFrame(conn, header)
	if err != nil {
		return nil, err
	}
	return frameData, nil
}

// runMediaDataLoop runs the media data loop using the provided connection
func (c *conn) runMediaDataLoop(conn net.Conn) error {
	for {
		conn.SetReadDeadline(time.Now().Add(time.Duration(c.readTimeout)))
		header, err := c.readFrameHeader(conn)
		if err != nil {
			c.parent.Log(logger.Error, "error reading frame header: %v", err)
			return err
		}
		frameData, err := c.readMediaFrame(conn, header)
		if err != nil {
			c.parent.Log(logger.Error, "error reading media frame: %v", err)
			return err
		}
		err = c.processFrame(header, frameData)
		if err != nil {
			c.parent.Log(logger.Warn, "error processing frame: %v", err)
		}
		c.mutex.Lock()
		c.bytesReceived += uint64(tcp.FrameHeaderSize + header.MediaFrmLen)
		c.mutex.Unlock()
	}
}

// processFrame processes a media frame using the TCP protocol parser
func (c *conn) processFrame(header *tcp.FrameHeader, frameData []byte) error {
	if header.IsVideoFrame() {
		return c.processVideoFrame(header, frameData)
	} else if header.IsAudioFrame() {
		return c.processAudioFrame(header, frameData)
	}

	return fmt.Errorf("unsupported stream type: %d", header.StreamType)
}

// processVideoFrame processes a video frame
func (c *conn) processVideoFrame(header *tcp.FrameHeader, frameData []byte) error {
	// Initialize the media parser if it doesn't exist yet
	if c.mediaParser == nil {
		c.mediaParser = tcp.NewMediaParser(header.CodecType)
		c.parent.Log(logger.Debug, "initialized media parser for codec: %s", header.GetCodecName())
	}

	// Parse the frame to extract NAL units
	nals, err := c.mediaParser.ProcessFrame(header, frameData)
	if err != nil {
		return fmt.Errorf("error parsing video frame: %w", err)
	}

	// Log information about the parsed frame
	c.parent.Log(logger.Debug, "parsed %s video frame, type: %d, extracted %d NAL units",
		header.GetCodecName(), header.FrmType, len(nals))

	// Check if we have a key frame (I-frame)
	if header.IsKeyFrame() {
		c.parent.Log(logger.Debug, "received key frame with %d NAL units", len(nals))
	}

	// Process the NAL units
	err = c.processVideoNALUnits(header, nals)
	if err != nil {
		return fmt.Errorf("error processing video NAL units: %w", err)
	}

	return nil
}

// processAudioFrame processes an audio frame
func (c *conn) processAudioFrame(header *tcp.FrameHeader, frameData []byte) error {
	// Initialize the media parser if it doesn't exist yet
	if c.mediaParser == nil {
		c.mediaParser = tcp.NewMediaParser(header.CodecType)
		c.parent.Log(logger.Debug, "initialized media parser for codec: %s", header.GetCodecName())
	}

	c.mediaParser.InitializeAudioParams(header.CodecType)

	// Parse the audio frame (G.711 data)
	audioData, err := c.mediaParser.ParseAudioFrame(frameData, header)
	if err != nil {
		return fmt.Errorf("error parsing audio frame: %w", err)
	}

	// Log information about the parsed frame
	c.parent.Log(logger.Debug, "parsed %s audio frame, %d bytes",
		header.GetCodecName(), len(audioData))

	// Process the audio data
	err = c.processAudioData(header, audioData)
	if err != nil {
		return fmt.Errorf("error processing audio data: %w", err)
	}

	return nil
}

// processVideoNALUnits processes the extracted video NAL units and converts them to MediaMTX streams
func (c *conn) processVideoNALUnits(header *tcp.FrameHeader, nals []tcp.NalUnit) error {
	// Count key NALs (SPS, PPS, IDR, etc.)
	keyNALs := 0
	for _, nal := range nals {
		if nal.IsKeyNal {
			keyNALs++
		}
	}

	c.parent.Log(logger.Debug, "processing %d video NAL units (%d key NALs)", len(nals), keyNALs)

	// Check if we have complete video parameters
	if c.mediaParser.HasVideoParameters() {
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

// processAudioData processes the extracted audio data and converts it to MediaMTX streams
func (c *conn) processAudioData(header *tcp.FrameHeader, audioData []byte) error {
	c.parent.Log(logger.Debug, "processing %d bytes of audio data", len(audioData))

	// Check if we have complete audio parameters
	if c.mediaParser.HasAudioParameters() {
		params := c.mediaParser.GetAudioParameters()
		c.parent.Log(logger.Debug, "audio parameters: %d Hz, %d channels, codec: %s",
			params.SampleRate, params.Channels, header.GetCodecName())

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
		// c.pathName = "tcp_" + strconv.Itoa(int(streamIdentifier))
		c.pathName = "tcp_" + uuid.NewString()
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
