package tcp

import (
	"testing"
)

func TestG711AudioSupport(t *testing.T) {
	// Test G.711 A-law codec support
	t.Run("G711A", func(t *testing.T) {
		parser := NewMediaParser(CodecTypeG711A)

		// Create a mock frame header for audio
		header := &FrameHeader{
			StreamType:    StreamTypeAudio,
			CodecType:     CodecTypeG711A,
			AudSampleFrq:  8000,
			TimeStampSec:  1000,
			TimeStampMsec: 500,
		}

		// Mock G.711 audio data (160 bytes for 20ms at 8kHz)
		audioData := make([]byte, 160)
		for i := range audioData {
			audioData[i] = byte(i % 256)
		}

		// Parse the audio frame
		parsedData, err := parser.ParseAudioFrame(audioData, header)
		if err != nil {
			t.Fatalf("Failed to parse G.711A audio frame: %v", err)
		}

		// Verify the parsed data matches input
		if len(parsedData) != len(audioData) {
			t.Errorf("Expected %d bytes, got %d", len(audioData), len(parsedData))
		}

		// Verify audio parameters were extracted
		if !parser.HasAudioParameters() {
			t.Error("Audio parameters should be available after parsing")
		}

		params := parser.GetAudioParameters()
		if params.SampleRate != 8000 {
			t.Errorf("Expected sample rate 8000, got %d", params.SampleRate)
		}

		if params.Channels != 1 {
			t.Errorf("Expected 1 channel, got %d", params.Channels)
		}

		if params.CodecType != CodecTypeG711A {
			t.Errorf("Expected codec type %d, got %d", CodecTypeG711A, params.CodecType)
		}
	})

	// Test G.711 μ-law codec support
	t.Run("G711U", func(t *testing.T) {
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

		// Parse the audio frame
		parsedData, err := parser.ParseAudioFrame(audioData, header)
		if err != nil {
			t.Fatalf("Failed to parse G.711U audio frame: %v", err)
		}

		// Verify the parsed data matches input
		if len(parsedData) != len(audioData) {
			t.Errorf("Expected %d bytes, got %d", len(audioData), len(parsedData))
		}

		// Verify audio parameters were extracted
		if !parser.HasAudioParameters() {
			t.Error("Audio parameters should be available after parsing")
		}

		params := parser.GetAudioParameters()
		if params.CodecType != CodecTypeG711U {
			t.Errorf("Expected codec type %d, got %d", CodecTypeG711U, params.CodecType)
		}
	})
}

func TestFrameHeaderAudioSupport(t *testing.T) {
	// Test audio frame identification
	audioHeader := &FrameHeader{
		StreamType: StreamTypeAudio,
		CodecType:  CodecTypeG711A,
	}

	if !audioHeader.IsAudioFrame() {
		t.Error("Audio frame should be identified as audio")
	}

	if audioHeader.IsVideoFrame() {
		t.Error("Audio frame should not be identified as video")
	}

	// Test video frame identification
	videoHeader := &FrameHeader{
		StreamType: StreamTypeVideo,
		CodecType:  CodecTypeH264,
	}

	if !videoHeader.IsVideoFrame() {
		t.Error("Video frame should be identified as video")
	}

	if videoHeader.IsAudioFrame() {
		t.Error("Video frame should not be identified as audio")
	}
}

func TestCodecNames(t *testing.T) {
	tests := []struct {
		codecType    uint8
		expectedName string
	}{
		{CodecTypeH264, "H264"},
		{CodecTypeH265, "H265"},
		{CodecTypeG711A, "G711A"},
		{CodecTypeG711U, "G711U"},
	}

	for _, test := range tests {
		header := &FrameHeader{CodecType: test.codecType}
		if name := header.GetCodecName(); name != test.expectedName {
			t.Errorf("Expected codec name %s, got %s", test.expectedName, name)
		}
	}
}
