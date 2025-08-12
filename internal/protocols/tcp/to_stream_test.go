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
	require.Len(t, medias, 2) // Both video and audio (audio has default parameters)

	// Find video media
	var videoMedia *description.Media
	for _, media := range medias {
		if media.Type == description.MediaTypeVideo {
			videoMedia = media
			break
		}
	}
	require.NotNil(t, videoMedia)

	// Verify video format
	require.Len(t, videoMedia.Formats, 1)
	h264Format, ok := videoMedia.Formats[0].(*format.H264)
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
	require.Len(t, medias, 2) // Both video and audio (audio has default parameters)

	// Find video media
	var videoMedia *description.Media
	for _, media := range medias {
		if media.Type == description.MediaTypeVideo {
			videoMedia = media
			break
		}
	}
	require.NotNil(t, videoMedia)

	// Verify video format
	require.Len(t, videoMedia.Formats, 1)
	h265Format, ok := videoMedia.Formats[0].(*format.H265)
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

func TestToStreamG711(t *testing.T) {
	// Test G.711 A-law
	t.Run("G711A", func(t *testing.T) {
		// Create a media parser for G.711 A-law
		parser := NewMediaParser(CodecTypeG711A)

		// Create a mock frame header for audio
		header := &FrameHeader{
			StreamType:    StreamTypeAudio,
			CodecType:     CodecTypeG711A,
			AudSampleFrq:  8000,
			TimeStampSec:  1000,
			TimeStampMsec: 500,
		}

		// Mock G.711 audio data
		audioData := make([]byte, 160)
		for i := range audioData {
			audioData[i] = byte(i % 256)
		}

		// Parse the audio frame to populate parameters
		_, err := parser.ParseAudioFrame(audioData, header)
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
		require.Equal(t, description.MediaTypeAudio, medias[0].Type)
		require.Len(t, medias[0].Formats, 1)

		// Verify G.711 format
		g711Format, ok := medias[0].Formats[0].(*format.G711)
		require.True(t, ok)
		require.Equal(t, uint8(8), g711Format.PayloadTyp) // PCMA
		require.False(t, g711Format.MULaw)                // A-law
	})

	// Test G.711 μ-law
	t.Run("G711U", func(t *testing.T) {
		// Create a media parser for G.711 μ-law
		parser := NewMediaParser(CodecTypeG711U)

		// Create a mock frame header for audio
		header := &FrameHeader{
			StreamType:    StreamTypeAudio,
			CodecType:     CodecTypeG711U,
			AudSampleFrq:  8000,
			TimeStampSec:  1000,
			TimeStampMsec: 500,
		}

		// Mock G.711 audio data
		audioData := make([]byte, 160)
		for i := range audioData {
			audioData[i] = byte(i % 256)
		}

		// Parse the audio frame to populate parameters
		_, err := parser.ParseAudioFrame(audioData, header)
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
		require.Equal(t, description.MediaTypeAudio, medias[0].Type)
		require.Len(t, medias[0].Formats, 1)

		// Verify G.711 format
		g711Format, ok := medias[0].Formats[0].(*format.G711)
		require.True(t, ok)
		require.Equal(t, uint8(0), g711Format.PayloadTyp) // PCMU
		require.True(t, g711Format.MULaw)                 // μ-law
	})
}

func TestToStreamMixedMedia(t *testing.T) {
	// Note: The current implementation only supports a single MediaParser
	// This test demonstrates a parser that has both video and audio capabilities

	// Create a media parser that will handle both video and audio
	parser := NewMediaParser(CodecTypeH264)

	// Parse mock video frame to populate video parameters
	videoFrame := createMockH264Frame()
	_, err := parser.ParseFrame(videoFrame, FrameTypeI)
	require.NoError(t, err)

	// Parse mock audio frame to populate audio parameters
	audioHeader := &FrameHeader{
		StreamType:    StreamTypeAudio,
		CodecType:     CodecTypeG711A,
		AudSampleFrq:  8000,
		TimeStampSec:  1000,
		TimeStampMsec: 500,
	}
	audioData := make([]byte, 160)
	_, err = parser.ParseAudioFrame(audioData, audioHeader)
	require.NoError(t, err)

	// Create a nil stream pointer
	var strm *stream.Stream

	// Create ToStreamParams with the parser
	params := ToStreamParams{
		MediaParser: parser,
		Stream:      &strm,
	}

	// Call ToStream
	medias, err := ToStream(params)
	require.NoError(t, err)
	require.Len(t, medias, 2) // Both video and audio

	// Find video and audio medias
	var videoMedia, audioMedia *description.Media
	for _, media := range medias {
		if media.Type == description.MediaTypeVideo {
			videoMedia = media
		} else if media.Type == description.MediaTypeAudio {
			audioMedia = media
		}
	}

	// Verify both medias exist
	require.NotNil(t, videoMedia)
	require.NotNil(t, audioMedia)

	// Verify video format
	_, ok := videoMedia.Formats[0].(*format.H264)
	require.True(t, ok)

	// Verify audio format
	_, ok = audioMedia.Formats[0].(*format.G711)
	require.True(t, ok)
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

	// Call ToStream - should succeed with just audio media (since video parameters are missing)
	medias, err := ToStream(params)
	require.NoError(t, err)
	require.Len(t, medias, 1) // Only audio media (video parameters missing)

	// Verify it's audio media
	require.Equal(t, description.MediaTypeAudio, medias[0].Type)
	_, ok := medias[0].Formats[0].(*format.G711)
	require.True(t, ok)
}

func TestToStreamUnsupportedCodec(t *testing.T) {
	// Create a nil stream pointer
	var strm *stream.Stream

	// Create a media parser with unsupported video codec
	parser := NewMediaParser(0xFF) // Invalid video codec

	// Create ToStreamParams
	params := ToStreamParams{
		MediaParser: parser,
		Stream:      &strm,
	}

	// Call ToStream - should succeed with just audio media (default G.711 audio is supported)
	medias, err := ToStream(params)
	require.NoError(t, err)
	require.Len(t, medias, 1) // Only audio media (video codec unsupported)

	// Verify it's audio media
	require.Equal(t, description.MediaTypeAudio, medias[0].Type)
	_, ok := medias[0].Formats[0].(*format.G711)
	require.True(t, ok)
}
