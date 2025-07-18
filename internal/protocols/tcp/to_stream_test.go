package tcp

import (
	"testing"

	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/bluenviron/mediamtx/internal/stream"
	"github.com/stretchr/testify/require"
)

func TestToStreamH264(t *testing.T) {
	// Create a media parser for H.264
	parser := NewMediaParser(CodecTypeH264)

	// Parse a mock H.264 frame to populate the parser with SPS/PPS
	frame := createMockH264Frame()
	_, err := parser.ParseFrame(frame, FrameTypeI)
	require.NoError(t, err)

	// Create a nil stream pointer for now
	var strm *stream.Stream

	// Create ToStreamParams
	params := ToStreamParams{
		MediaParser: parser,
		Stream:      &strm,
	}

	// Call ToStream
	medias, err := ToStream(params)
	require.NoError(t, err)
	require.Len(t, medias, 1)

	// Verify media type and format
	require.Equal(t, description.MediaTypeVideo, medias[0].Type)
	require.Len(t, medias[0].Formats, 1)

	// Verify H.264 format
	h264Format, ok := medias[0].Formats[0].(*format.H264)
	require.True(t, ok)
	require.Equal(t, uint8(96), h264Format.PayloadTyp)
	require.Equal(t, 1, h264Format.PacketizationMode)
	require.NotEmpty(t, h264Format.SPS)
	require.NotEmpty(t, h264Format.PPS)

	// Test the frame handler directly
	frameHandler := parser.frameHandler
	require.NotNil(t, frameHandler)

	// Create a mock frame header
	header := createValidFrameHeader()
	header.CodecType = CodecTypeH264
	header.FrmType = FrameTypeI
	header.TimeStampSec = 1234
	header.TimeStampMsec = 567

	// Get NAL units from the frame
	nals, err := parser.ParseFrame(frame, FrameTypeI)
	require.NoError(t, err)
	require.Len(t, nals, 3) // SPS, PPS, IDR
}

func TestToStreamH265(t *testing.T) {
	// Create a media parser for H.265
	parser := NewMediaParser(CodecTypeH265)

	// Parse a mock H.265 frame to populate the parser with VPS/SPS/PPS
	frame := createMockH265Frame()
	_, err := parser.ParseFrame(frame, FrameTypeI)
	require.NoError(t, err)

	// Create a nil stream pointer for now
	var strm *stream.Stream

	// Create ToStreamParams
	params := ToStreamParams{
		MediaParser: parser,
		Stream:      &strm,
	}

	// Call ToStream
	medias, err := ToStream(params)
	require.NoError(t, err)
	require.Len(t, medias, 1)

	// Verify media type and format
	require.Equal(t, description.MediaTypeVideo, medias[0].Type)
	require.Len(t, medias[0].Formats, 1)

	// Verify H.265 format
	h265Format, ok := medias[0].Formats[0].(*format.H265)
	require.True(t, ok)
	require.Equal(t, uint8(96), h265Format.PayloadTyp)
	require.NotEmpty(t, h265Format.VPS)
	require.NotEmpty(t, h265Format.SPS)
	require.NotEmpty(t, h265Format.PPS)

	// Test the frame handler directly
	frameHandler := parser.frameHandler
	require.NotNil(t, frameHandler)

	// Create a mock frame header
	header := createValidFrameHeader()
	header.CodecType = CodecTypeH265
	header.FrmType = FrameTypeI
	header.TimeStampSec = 1234
	header.TimeStampMsec = 567

	// Get NAL units from the frame
	nals, err := parser.ParseFrame(frame, FrameTypeI)
	require.NoError(t, err)
	require.Len(t, nals, 4) // VPS, SPS, PPS, IDR
}

func TestToStreamMissingParameters(t *testing.T) {
	// Create a nil stream pointer
	var strm *stream.Stream

	// Create a media parser for H.264 without parameters
	parser := NewMediaParser(CodecTypeH264)

	// Create ToStreamParams
	params := ToStreamParams{
		MediaParser: parser,
		Stream:      &strm,
	}

	// Call ToStream - should fail due to missing parameters
	_, err := ToStream(params)
	require.Error(t, err)
	require.Equal(t, ErrMissingParameters, err)
}

func TestToStreamUnsupportedCodec(t *testing.T) {
	// Create a nil stream pointer
	var strm *stream.Stream

	// Create a media parser with unsupported codec
	parser := NewMediaParser(0xFF) // Invalid codec

	// Create ToStreamParams
	params := ToStreamParams{
		MediaParser: parser,
		Stream:      &strm,
	}

	// Call ToStream - should fail due to unsupported codec
	_, err := ToStream(params)
	require.Error(t, err)
	require.Equal(t, ErrUnsupportedCodec, err)
}
