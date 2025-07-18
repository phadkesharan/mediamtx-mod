package tcp

import (
	"bytes"
	"io"
	"testing"
)

func TestMediaParserH264(t *testing.T) {
	// Create a new H.264 media parser
	parser := NewMediaParser(CodecTypeH264)

	// Test with a valid H.264 frame containing SPS, PPS, and IDR NAL units
	t.Run("Valid H.264 frame", func(t *testing.T) {
		// Create a mock H.264 frame with SPS, PPS, and IDR NAL units
		frame := createMockH264Frame()

		// Parse the frame
		nals, err := parser.ParseFrame(frame, FrameTypeI)
		if err != nil {
			t.Fatalf("Failed to parse H.264 frame: %v", err)
		}

		// Check that we found the expected number of NAL units
		if len(nals) != 3 {
			t.Errorf("Expected 3 NAL units, got %d", len(nals))
		}

		// Check that we found SPS, PPS, and IDR NAL units
		var foundSPS, foundPPS, foundIDR bool
		for _, nal := range nals {
			switch nal.Type {
			case H264NalTypeSPS:
				foundSPS = true
			case H264NalTypePPS:
				foundPPS = true
			case H264NalTypeIDR:
				foundIDR = true
			}
		}

		if !foundSPS {
			t.Error("SPS NAL unit not found")
		}
		if !foundPPS {
			t.Error("PPS NAL unit not found")
		}
		if !foundIDR {
			t.Error("IDR NAL unit not found")
		}

		// Check that parameters were extracted
		params := parser.GetVideoParameters()
		// We'll just check that we have SPS/PPS data rather than dimensions
		if len(params.SPSData) == 0 || len(params.PPSData) == 0 {
			t.Error("Failed to extract SPS/PPS data")
		}

		// Check that we've seen a key frame
		if !parser.HasSeenKeyFrame() {
			t.Error("Parser should have seen a key frame")
		}

		// Check that we have complete parameters
		if !parser.HasParameters() {
			t.Error("Parser should have complete parameters")
		}
	})

	// Test with an invalid frame (no start codes)
	t.Run("Invalid frame (no start codes)", func(t *testing.T) {
		// Create a mock invalid frame with no start codes
		frame := []byte{0x01, 0x02, 0x03, 0x04, 0x05}

		// Parse the frame
		_, err := parser.ParseFrame(frame, FrameTypeP)
		if err == nil {
			t.Fatal("Expected error for frame with no start codes, got nil")
		}

		if err != ErrNoStartCode {
			t.Errorf("Expected ErrNoStartCode, got: %v", err)
		}
	})

	// Test with a P-frame
	t.Run("P-frame", func(t *testing.T) {
		// Create a mock P-frame
		frame := createMockH264PFrame()

		// Parse the frame
		nals, err := parser.ParseFrame(frame, FrameTypeP)
		if err != nil {
			t.Fatalf("Failed to parse H.264 P-frame: %v", err)
		}

		// Check that we found the expected number of NAL units
		if len(nals) != 1 {
			t.Errorf("Expected 1 NAL unit, got %d", len(nals))
		}

		// Check that the NAL unit is not marked as a key NAL
		if nals[0].IsKeyNal {
			t.Error("P-frame NAL unit should not be marked as key NAL")
		}

		// Check that the last frame type is P
		if parser.GetLastFrameType() != FrameTypeP {
			t.Errorf("Expected last frame type to be P (%d), got %d", FrameTypeP, parser.GetLastFrameType())
		}
	})
}

func TestMediaParserH265(t *testing.T) {
	// Create a new H.265 media parser
	parser := NewMediaParser(CodecTypeH265)

	// Test with a valid H.265 frame containing VPS, SPS, PPS, and IDR NAL units
	t.Run("Valid H.265 frame", func(t *testing.T) {
		// Create a mock H.265 frame with VPS, SPS, PPS, and IDR NAL units
		frame := createMockH265Frame()

		// Parse the frame
		nals, err := parser.ParseFrame(frame, FrameTypeI)
		if err != nil {
			t.Fatalf("Failed to parse H.265 frame: %v", err)
		}

		// Check that we found the expected number of NAL units
		if len(nals) != 4 {
			t.Errorf("Expected 4 NAL units, got %d", len(nals))
		}

		// Check that we found VPS, SPS, PPS, and IDR NAL units
		var foundVPS, foundSPS, foundPPS, foundIDR bool
		for _, nal := range nals {
			switch nal.Type {
			case H265NalTypeVPS:
				foundVPS = true
			case H265NalTypeSPS:
				foundSPS = true
			case H265NalTypePPS:
				foundPPS = true
			case H265NalTypeIDR:
				foundIDR = true
			}
		}

		if !foundVPS {
			t.Error("VPS NAL unit not found")
		}
		if !foundSPS {
			t.Error("SPS NAL unit not found")
		}
		if !foundPPS {
			t.Error("PPS NAL unit not found")
		}
		if !foundIDR {
			t.Error("IDR NAL unit not found")
		}

		// Check that parameters were extracted
		params := parser.GetVideoParameters()
		if !params.IsH265 {
			t.Error("Parameters should be marked as H.265")
		}

		// Check that we've seen a key frame
		if !parser.HasSeenKeyFrame() {
			t.Error("Parser should have seen a key frame")
		}

		// Check that we have complete parameters
		if !parser.HasParameters() {
			t.Error("Parser should have complete parameters")
		}
	})
}

func TestReadMediaFrame(t *testing.T) {
	// Test reading a valid media frame
	t.Run("Valid media frame", func(t *testing.T) {
		// Create a mock frame header
		header := &FrameHeader{
			MagicCode:   DefaultMagicCode,
			MediaFrmLen: 10,
		}

		// Create a mock frame data
		frameData := []byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0A}
		reader := bytes.NewReader(frameData)

		// Read the frame
		data, err := ReadMediaFrame(reader, header)
		if err != nil {
			t.Fatalf("Failed to read media frame: %v", err)
		}

		// Check that we read the expected data
		if !bytes.Equal(data, frameData) {
			t.Error("Read data does not match expected data")
		}
	})

	// Test reading a frame with insufficient data
	t.Run("Insufficient data", func(t *testing.T) {
		// Create a mock frame header
		header := &FrameHeader{
			MagicCode:   DefaultMagicCode,
			MediaFrmLen: 10,
		}

		// Create a mock frame data with insufficient bytes
		frameData := []byte{0x01, 0x02, 0x03, 0x04, 0x05}
		reader := bytes.NewReader(frameData)

		// Read the frame
		_, err := ReadMediaFrame(reader, header)
		if err == nil {
			t.Fatal("Expected error for insufficient data, got nil")
		}

		if err != io.ErrUnexpectedEOF {
			t.Errorf("Expected io.ErrUnexpectedEOF, got: %v", err)
		}
	})

	// Test reading a frame with zero length
	t.Run("Zero length", func(t *testing.T) {
		// Create a mock frame header with zero length
		header := &FrameHeader{
			MagicCode:   DefaultMagicCode,
			MediaFrmLen: 0,
		}

		// Create a mock reader
		reader := bytes.NewReader([]byte{})

		// Read the frame
		_, err := ReadMediaFrame(reader, header)
		if err == nil {
			t.Fatal("Expected error for zero length, got nil")
		}

		if err != ErrInvalidMediaLength {
			t.Errorf("Expected ErrInvalidMediaLength, got: %v", err)
		}
	})
}

func TestCreateAnnexBNalUnit(t *testing.T) {
	// Test creating an H.264 NAL unit
	t.Run("H.264 NAL unit", func(t *testing.T) {
		// Create an H.264 NAL unit
		nalType := uint8(H264NalTypeSPS)
		data := []byte{0x01, 0x02, 0x03, 0x04}
		nal := CreateAnnexBNalUnit(nalType, data, false)

		// Check the start code
		if !bytes.Equal(nal[:4], []byte{0, 0, 0, 1}) {
			t.Error("NAL unit should start with 0x00000001")
		}

		// Check the NAL header
		if nal[4] != (0x60 | nalType) {
			t.Errorf("Expected NAL header 0x%02X, got 0x%02X", 0x60|nalType, nal[4])
		}

		// Check the payload
		if !bytes.Equal(nal[5:], data) {
			t.Error("NAL unit payload does not match expected data")
		}
	})

	// Test creating an H.265 NAL unit
	t.Run("H.265 NAL unit", func(t *testing.T) {
		// Create an H.265 NAL unit
		nalType := uint8(H265NalTypeSPS)
		data := []byte{0x01, 0x02, 0x03, 0x04}
		nal := CreateAnnexBNalUnit(nalType, data, true)

		// Check the start code
		if !bytes.Equal(nal[:4], []byte{0, 0, 0, 1}) {
			t.Error("NAL unit should start with 0x00000001")
		}

		// Check the NAL header (2 bytes in H.265)
		if nal[4] != 0x01 {
			t.Errorf("Expected first NAL header byte 0x01, got 0x%02X", nal[4])
		}
		if nal[5] != ((nalType << 1) & 0x7E) {
			t.Errorf("Expected second NAL header byte 0x%02X, got 0x%02X", (nalType<<1)&0x7E, nal[5])
		}

		// Check the payload
		if !bytes.Equal(nal[6:], data) {
			t.Error("NAL unit payload does not match expected data")
		}
	})
}

// Helper function to create a mock H.264 frame with SPS, PPS, and IDR NAL units
func createMockH264Frame() []byte {
	// SPS NAL unit with valid width/height data
	// This is a real SPS for a 320x240 video
	sps := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x67,             // NAL type 7 (SPS)
		0x42, 0x00, 0x0A, // Profile, constraints, level
		0xF8, 0x41, 0x68, 0x1E, // SPS data with width/height info
		0x04, 0x22, 0x89, 0x40, // More SPS data
		0x00, 0x00, 0x03, 0x00, // More SPS data
		0x04, 0x00, 0x00, 0x03, // More SPS data
		0x00, 0x78, 0xC1, 0x8C, // More SPS data
		0xB0, // End of SPS data
	}

	// PPS NAL unit (simplified)
	pps := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x68,             // NAL type 8 (PPS)
		0xCE, 0x38, 0x80, // PPS data (simplified)
	}

	// IDR slice NAL unit (simplified)
	idr := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x65,                   // NAL type 5 (IDR)
		0x88, 0x84, 0x21, 0xA0, // IDR data (simplified)
		0x50, 0x05, 0xBA, 0x10, // More IDR data
		0x00, 0x00, 0x03, 0x00, // More IDR data
		0x00, 0x03, 0x00, 0x00, // More IDR data
	}

	// Combine all NAL units
	return append(append(sps, pps...), idr...)
}

// Helper function to create a mock H.264 P-frame
func createMockH264PFrame() []byte {
	// P-slice NAL unit (simplified)
	pSlice := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x41,                   // NAL type 1 (non-IDR slice)
		0x9A, 0x74, 0xF4, 0x20, // P-slice data (simplified)
		0x50, 0x05, 0xBA, 0x10, // More P-slice data
		0x00, 0x00, 0x03, 0x00, // More P-slice data
	}

	return pSlice
}

// Helper function to create a mock H.265 frame with VPS, SPS, PPS, and IDR NAL units
func createMockH265Frame() []byte {
	// VPS NAL unit (simplified)
	vps := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x40,                   // NAL type 32 (VPS)
		0x01,                   // VPS data (simplified)
		0x0C, 0x01, 0xFF, 0xFF, // More VPS data
		0x01, 0x60, 0x00, 0x00, // More VPS data
	}

	// SPS NAL unit (simplified)
	sps := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x42,                   // NAL type 33 (SPS)
		0x01,                   // SPS data (simplified)
		0x01, 0x01, 0x60, 0x00, // More SPS data
		0x00, 0x03, 0x00, 0x00, // More SPS data
		0x03, 0x00, 0x00, 0x03, // More SPS data
	}

	// PPS NAL unit (simplified)
	pps := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x44,             // NAL type 34 (PPS)
		0x01,             // PPS data (simplified)
		0xC0, 0x70, 0xB0, // More PPS data
	}

	// IDR slice NAL unit (simplified)
	idr := []byte{
		0x00, 0x00, 0x00, 0x01, // Start code
		0x26,                   // NAL type 19 (IDR)
		0x01,                   // IDR data (simplified)
		0xAF, 0x06, 0xB0, 0x04, // More IDR data
		0x00, 0x00, 0x03, 0x00, // More IDR data
		0x00, 0x03, 0x00, 0x00, // More IDR data
	}

	// Combine all NAL units
	return append(append(append(vps, sps...), pps...), idr...)
}
