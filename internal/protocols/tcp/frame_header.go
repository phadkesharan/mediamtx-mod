package tcp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

const (
	// FrameHeaderSize is the size of the TCP Media Protocol frame header in bytes
	FrameHeaderSize = 40

	// Default magic code for TCP Media Protocol
	DefaultMagicCode uint32 = 511
)

// Stream types
const (
	StreamTypeVideo uint8 = 0x00 // Video stream
	StreamTypeAudio uint8 = 0x01 // Audio stream
)

// Video codec types
const (
	CodecTypeH264 uint8 = 0x02
	CodecTypeH265 uint8 = 0x05
)

// Audio codec types
const (
	CodecTypeG711A uint8 = 10 // G.711 A-law
	CodecTypeG711U uint8 = 1  // G.711 μ-law
)

// Frame types
const (
	FrameTypeI uint8 = 0x01 // I-frame
	FrameTypeP uint8 = 0x02 // P-frame
	FrameTypeB uint8 = 0x03 // B-frame
)

// Common errors
var (
	ErrInvalidMagicCode   = errors.New("invalid magic code")
	ErrInvalidHeaderSize  = errors.New("invalid header size")
	ErrInvalidMediaLength = errors.New("invalid media frame length")
	ErrUnsupportedCodec   = errors.New("unsupported codec type")
	ErrMalformedHeader    = errors.New("malformed frame header")
)

// FrameHeader represents the 40-byte header structure for TCP Media Protocol frames
type FrameHeader struct {
	MagicCode          uint32   // 4 bytes - Protocol identifier
	HeaderVersion      uint8    // 1 byte - Header format version
	ProductType        uint8    // 1 byte - Product/device type
	MediaFrmLen        uint32   // 4 bytes - Media data length
	TimeStampSec       uint32   // 4 bytes - Timestamp seconds
	TimeStampMsec      uint16   // 2 bytes - Timestamp milliseconds
	StreamType         uint8    // 1 byte - Stream type identifier
	CodecType          uint8    // 1 byte - Video codec (H.264/H.265)
	FPS                uint8    // 1 byte - Frames per second
	FrmType            uint8    // 1 byte - Frame type (I/P/B)
	VidResolution      uint8    // 1 byte - Video resolution code
	VidFormat          uint8    // 1 byte - Video format
	ScanType           uint8    // 1 byte - Progressive/Interlaced
	PlayBackStatus     uint8    // 1 byte - Playback status
	VidLoss            uint8    // 1 byte - Video loss indicator
	AudSampleFrq       uint16   // 2 bytes - Audio sample frequency
	PlaybackSynNum     uint8    // 1 byte - Playback sync number
	ReserveByte        [5]uint8 // 5 bytes - Reserved
	PreReserveMediaLen uint32   // 4 bytes - Pre-reserved media length
	CameraSeqNo        uint16   // 2 bytes - Camera sequence number
	FrameHeaderSize    uint8    // 1 byte - Size of the frame header (40 bytes)
}

// ParseFrameHeader reads a frame header from the provided reader
func ParseFrameHeader(r io.Reader) (*FrameHeader, error) {
	buf := make([]byte, FrameHeaderSize)

	// Read the full header
	n, err := io.ReadFull(r, buf)
	if err != nil {
		return nil, err
	}

	if n != FrameHeaderSize {
		return nil, fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidHeaderSize, FrameHeaderSize, n)
	}

	header := &FrameHeader{}

	// Parse fields from buffer using little-endian byte order
	header.MagicCode = binary.LittleEndian.Uint32(buf[0:4])
	header.HeaderVersion = buf[4]
	header.ProductType = buf[5]
	header.MediaFrmLen = binary.LittleEndian.Uint32(buf[6:10])
	header.TimeStampSec = binary.LittleEndian.Uint32(buf[10:14])
	header.TimeStampMsec = binary.LittleEndian.Uint16(buf[14:16])
	header.StreamType = buf[17]
	header.CodecType = buf[18]
	header.FPS = buf[19]
	header.FrmType = buf[20]
	header.VidResolution = buf[21]
	header.VidFormat = buf[22]
	header.ScanType = buf[23]
	header.PlayBackStatus = buf[24]
	header.VidLoss = buf[25]
	header.AudSampleFrq = binary.LittleEndian.Uint16(buf[26:28])
	header.PlaybackSynNum = buf[28]

	// Copy reserved bytes
	copy(header.ReserveByte[:], buf[29:34])

	header.PreReserveMediaLen = binary.LittleEndian.Uint32(buf[33:37])
	header.CameraSeqNo = binary.LittleEndian.Uint16(buf[37:39])

	// Last byte is unused in the 40-byte header
	header.FrameHeaderSize = buf[39]

	// Remove Header size from MediaFrmLen
	header.MediaFrmLen = header.MediaFrmLen - 40

	return header, nil
}

// Validate checks if the frame header is valid
func (h *FrameHeader) Validate(requiredMagicCode uint32) error {
	// Check magic code if required
	if requiredMagicCode != 0 && h.MagicCode != requiredMagicCode {
		return fmt.Errorf("%w: expected 0x%08x, got 0x%08x",
			ErrInvalidMagicCode, requiredMagicCode, h.MagicCode)
	}

	// Check media frame length
	if h.MediaFrmLen == 0 || h.MediaFrmLen > 10*1024*1024 { // 10MB max as a reasonable limit
		return fmt.Errorf("%w: %d", ErrInvalidMediaLength, h.MediaFrmLen)
	}

	// Check codec type based on stream type
	if h.StreamType == StreamTypeVideo {
		if h.CodecType != CodecTypeH264 && h.CodecType != CodecTypeH265 {
			return fmt.Errorf("%w: video codec %d", ErrUnsupportedCodec, h.CodecType)
		}
	} else if h.StreamType == StreamTypeAudio {
		if h.CodecType != CodecTypeG711A && h.CodecType != CodecTypeG711U {
			return fmt.Errorf("%w: audio codec %d", ErrUnsupportedCodec, h.CodecType)
		}
	} else {
		return fmt.Errorf("unsupported stream type: %d", h.StreamType)
	}

	return nil
}

// Bytes converts the frame header to a byte slice
func (h *FrameHeader) Bytes() []byte {
	buf := make([]byte, FrameHeaderSize)

	binary.LittleEndian.PutUint32(buf[0:4], h.MagicCode)
	buf[4] = h.HeaderVersion
	buf[5] = h.ProductType
	binary.LittleEndian.PutUint32(buf[6:10], h.MediaFrmLen)
	binary.LittleEndian.PutUint32(buf[10:14], h.TimeStampSec)
	binary.LittleEndian.PutUint16(buf[14:16], h.TimeStampMsec)
	buf[16] = h.StreamType
	buf[17] = h.CodecType
	buf[18] = h.FPS
	buf[19] = h.FrmType
	buf[20] = h.VidResolution
	buf[21] = h.VidFormat
	buf[22] = h.ScanType
	buf[23] = h.PlayBackStatus
	buf[24] = h.VidLoss
	binary.LittleEndian.PutUint16(buf[25:27], h.AudSampleFrq)
	buf[27] = h.PlaybackSynNum

	// Copy reserved bytes
	copy(buf[28:33], h.ReserveByte[:])

	binary.LittleEndian.PutUint32(buf[33:37], h.PreReserveMediaLen)
	binary.LittleEndian.PutUint16(buf[37:39], h.CameraSeqNo)

	// Last byte is unused
	buf[39] = 0

	return buf
}

// IsKeyFrame returns true if the frame is a key frame (I-frame)
func (h *FrameHeader) IsKeyFrame() bool {
	return h.FrmType == FrameTypeI
}

// GetCodecName returns the codec name as a string
func (h *FrameHeader) GetCodecName() string {

	if h.StreamType == StreamTypeAudio {
		switch h.CodecType {
		case CodecTypeG711A:
			return "G711A"
		case CodecTypeG711U:
			return "G711U"
		default:
			return "Unknown Audio Codec"
		}
	} else {
		switch h.CodecType {
		case CodecTypeH264:
			return "H264"
		case CodecTypeH265:
			return "H265"
		default:
			return "Unknown Video Codec"
		}
	}
}

// IsVideoFrame returns true if this is a video frame
func (h *FrameHeader) IsVideoFrame() bool {
	return h.StreamType == StreamTypeVideo
}

// IsAudioFrame returns true if this is an audio frame
func (h *FrameHeader) IsAudioFrame() bool {
	return h.StreamType == StreamTypeAudio
}

// GetTimestampMS returns the timestamp in milliseconds
func (h *FrameHeader) GetTimestampMS() uint64 {
	return uint64(h.TimeStampSec)*1000 + uint64(h.TimeStampMsec)
}
