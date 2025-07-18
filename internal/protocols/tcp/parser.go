package tcp

import (
	"bytes"
	"errors"
	"fmt"
	"io"
)

const (
	// NAL unit start code
	NalStartCode = 0x00000001
	// NAL unit start code prefix (3 bytes)
	NalStartCodePrefix = 0x000001

	// H.264 NAL unit types
	H264NalTypeSlice    = 1  // Coded slice
	H264NalTypeDPA      = 2  // Data Partition A
	H264NalTypeDPB      = 3  // Data Partition B
	H264NalTypeDPC      = 4  // Data Partition C
	H264NalTypeIDR      = 5  // Coded slice of IDR picture
	H264NalTypeSEI      = 6  // Supplemental Enhancement Information
	H264NalTypeSPS      = 7  // Sequence Parameter Set
	H264NalTypePPS      = 8  // Picture Parameter Set
	H264NalTypeAUD      = 9  // Access Unit Delimiter
	H264NalTypeEOSEQ    = 10 // End of Sequence
	H264NalTypeEOSTREAM = 11 // End of Stream
	H264NalTypeFD       = 12 // Filler Data

	// H.265 NAL unit types
	H265NalTypeVPS = 32 // Video Parameter Set
	H265NalTypeSPS = 33 // Sequence Parameter Set
	H265NalTypePPS = 34 // Picture Parameter Set
	H265NalTypeIDR = 19 // IDR picture
	H265NalTypeCRA = 21 // Clean Random Access picture
)

// Common errors
var (
	ErrNoStartCode       = errors.New("no NAL start code found")
	ErrInvalidNalUnit    = errors.New("invalid NAL unit")
	ErrMissingParameters = errors.New("missing SPS/PPS parameters")
)

// NalUnit represents a Network Abstraction Layer unit in H.264/H.265 video
type NalUnit struct {
	Type     uint8  // NAL unit type
	Data     []byte // Raw NAL unit data (including header)
	IsKeyNal bool   // Whether this NAL unit is part of a key frame
}

// VideoParameters contains extracted video parameters from SPS/PPS
type VideoParameters struct {
	Width       int    // Video width in pixels
	Height      int    // Video height in pixels
	ProfileIDC  uint8  // Profile IDC (H.264)
	LevelIDC    uint8  // Level IDC (H.264)
	SPSData     []byte // Raw SPS data
	PPSData     []byte // Raw PPS data
	VPSData     []byte // Raw VPS data (H.265 only)
	IsH265      bool   // Whether this is H.265 video
	HasComplete bool   // Whether we have complete parameter sets
}

// FrameHandler is a function that processes parsed frames
type FrameHandler func(header *FrameHeader, nals []NalUnit)

// MediaParser handles parsing of media data from TCP frames
type MediaParser struct {
	codecType       uint8
	params          *VideoParameters
	nalBuffer       []byte
	lastFrameType   uint8
	hasSeenKeyFrame bool
	frameHandler    FrameHandler
}

// NewMediaParser creates a new media parser for the specified codec type
func NewMediaParser(codecType uint8) *MediaParser {
	return &MediaParser{
		codecType: codecType,
		params:    &VideoParameters{},
		nalBuffer: make([]byte, 0, 1024*1024), // 1MB initial capacity
	}
}

// ParseFrame parses a complete media frame and extracts NAL units
func (p *MediaParser) ParseFrame(data []byte, frameType uint8) ([]NalUnit, error) {
	p.lastFrameType = frameType
	isKeyFrame := frameType == FrameTypeI

	// Reset NAL buffer for new frame
	p.nalBuffer = p.nalBuffer[:0]

	// Find all NAL units in the frame
	nals, err := p.extractNalUnits(data, isKeyFrame)
	if err != nil {
		return nil, err
	}

	// Process NAL units for parameter extraction
	for _, nal := range nals {
		p.processNalUnit(nal)
	}

	// Mark that we've seen a key frame
	if isKeyFrame {
		p.hasSeenKeyFrame = true
	}

	return nals, nil
}

// extractNalUnits finds all NAL units in the given data
func (p *MediaParser) extractNalUnits(data []byte, isKeyFrame bool) ([]NalUnit, error) {
	var nals []NalUnit
	var startPos int

	// Look for NAL start codes
	for i := 0; i <= len(data)-4; i++ {
		// Check for 4-byte start code: 0x00000001
		if data[i] == 0 && data[i+1] == 0 && data[i+2] == 0 && data[i+3] == 1 {
			// If we've already found a start code, extract the NAL unit
			if startPos > 0 {
				nal, err := p.extractNalUnit(data[startPos:i], isKeyFrame)
				if err == nil {
					nals = append(nals, nal)
				}
			}
			startPos = i + 4
			i += 3 // Skip the start code bytes
		} else if i <= len(data)-3 && data[i] == 0 && data[i+1] == 0 && data[i+2] == 1 {
			// Check for 3-byte start code: 0x000001
			if startPos > 0 {
				nal, err := p.extractNalUnit(data[startPos:i], isKeyFrame)
				if err == nil {
					nals = append(nals, nal)
				}
			}
			startPos = i + 3
			i += 2 // Skip the start code bytes
		}
	}

	// Extract the last NAL unit if there is one
	if startPos > 0 && startPos < len(data) {
		nal, err := p.extractNalUnit(data[startPos:], isKeyFrame)
		if err == nil {
			nals = append(nals, nal)
		}
	}

	if len(nals) == 0 {
		return nil, ErrNoStartCode
	}

	return nals, nil
}

// extractNalUnit processes a single NAL unit
func (p *MediaParser) extractNalUnit(data []byte, isKeyFrame bool) (NalUnit, error) {
	if len(data) < 1 {
		return NalUnit{}, ErrInvalidNalUnit
	}

	var nalType uint8
	var isKeyNal bool

	if p.codecType == CodecTypeH264 {
		// H.264: NAL type is in the first byte (lower 5 bits)
		nalType = data[0] & 0x1F
		isKeyNal = nalType == H264NalTypeIDR || nalType == H264NalTypeSPS || nalType == H264NalTypePPS
	} else if p.codecType == CodecTypeH265 {
		// H.265: NAL type is in the first byte (bits 1-6)
		nalType = (data[0] >> 1) & 0x3F
		isKeyNal = nalType == H265NalTypeIDR || nalType == H265NalTypeCRA ||
			nalType == H265NalTypeSPS || nalType == H265NalTypePPS || nalType == H265NalTypeVPS
	} else {
		return NalUnit{}, ErrUnsupportedCodec
	}

	// For non-key frames, we still want to consider parameter sets as key NALs
	if !isKeyNal && p.codecType == CodecTypeH264 {
		isKeyNal = nalType == H264NalTypeSPS || nalType == H264NalTypePPS
	} else if !isKeyNal && p.codecType == CodecTypeH265 {
		isKeyNal = nalType == H265NalTypeSPS || nalType == H265NalTypePPS || nalType == H265NalTypeVPS
	}

	// Force key NAL flag if this is part of an I-frame
	if isKeyFrame {
		isKeyNal = true
	}

	return NalUnit{
		Type:     nalType,
		Data:     data,
		IsKeyNal: isKeyNal,
	}, nil
}

// processNalUnit extracts parameters from SPS/PPS NAL units
func (p *MediaParser) processNalUnit(nal NalUnit) {
	if p.codecType == CodecTypeH264 {
		switch nal.Type {
		case H264NalTypeSPS:
			p.params.SPSData = make([]byte, len(nal.Data))
			copy(p.params.SPSData, nal.Data)
			p.extractH264Parameters(nal.Data)
			p.params.IsH265 = false
		case H264NalTypePPS:
			p.params.PPSData = make([]byte, len(nal.Data))
			copy(p.params.PPSData, nal.Data)
		}
	} else if p.codecType == CodecTypeH265 {
		switch nal.Type {
		case H265NalTypeVPS:
			p.params.VPSData = make([]byte, len(nal.Data))
			copy(p.params.VPSData, nal.Data)
			p.params.IsH265 = true
		case H265NalTypeSPS:
			p.params.SPSData = make([]byte, len(nal.Data))
			copy(p.params.SPSData, nal.Data)
			p.extractH265Parameters(nal.Data)
		case H265NalTypePPS:
			p.params.PPSData = make([]byte, len(nal.Data))
			copy(p.params.PPSData, nal.Data)
		}
	}

	// Check if we have complete parameters
	if p.codecType == CodecTypeH264 {
		p.params.HasComplete = len(p.params.SPSData) > 0 && len(p.params.PPSData) > 0
	} else if p.codecType == CodecTypeH265 {
		p.params.HasComplete = len(p.params.VPSData) > 0 && len(p.params.SPSData) > 0 && len(p.params.PPSData) > 0
	}
}

// extractH264Parameters extracts video parameters from H.264 SPS
func (p *MediaParser) extractH264Parameters(spsData []byte) {
	if len(spsData) < 8 {
		return // Not enough data
	}

	// Extract profile_idc and level_idc
	p.params.ProfileIDC = spsData[1]
	p.params.LevelIDC = spsData[3]

	// SPS parsing is complex, we'll implement a simplified version
	// that extracts width and height using Exp-Golomb coded values
	// This is a simplified implementation and may not work for all SPS formats

	// Skip the first 4 bytes (NAL header + profile/level info)
	reader := bytes.NewReader(spsData[4:])

	// Skip seq_parameter_set_id
	_, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	// For High Profile (100, 110, 122, 244), we need to skip more fields
	if p.params.ProfileIDC == 100 || p.params.ProfileIDC == 110 ||
		p.params.ProfileIDC == 122 || p.params.ProfileIDC == 244 {
		// Skip chroma_format_idc
		chromaFormatIDC, err := readExpGolomb(reader)
		if err != nil {
			return
		}

		// Skip bit_depth_luma_minus8
		_, err = readExpGolomb(reader)
		if err != nil {
			return
		}

		// Skip bit_depth_chroma_minus8
		_, err = readExpGolomb(reader)
		if err != nil {
			return
		}

		// Skip qpprime_y_zero_transform_bypass_flag
		_, err = readBit(reader)
		if err != nil {
			return
		}

		// Skip seq_scaling_matrix_present_flag
		seqScalingMatrixPresentFlag, err := readBit(reader)
		if err != nil {
			return
		}

		if seqScalingMatrixPresentFlag == 1 {
			// Skip scaling matrices
			scalingListCount := 8
			if chromaFormatIDC != 3 {
				scalingListCount = 12
			}

			for i := 0; i < scalingListCount; i++ {
				seqScalingListPresentFlag, err := readBit(reader)
				if err != nil {
					return
				}

				if seqScalingListPresentFlag == 1 {
					// Skip scaling list
					if i < 6 {
						skipScalingList(reader, 16)
					} else {
						skipScalingList(reader, 64)
					}
				}
			}
		}
	}

	// Skip log2_max_frame_num_minus4
	_, err = readExpGolomb(reader)
	if err != nil {
		return
	}

	// Read pic_order_cnt_type
	picOrderCntType, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	if picOrderCntType == 0 {
		// Skip log2_max_pic_order_cnt_lsb_minus4
		_, err = readExpGolomb(reader)
		if err != nil {
			return
		}
	} else if picOrderCntType == 1 {
		// Skip delta_pic_order_always_zero_flag
		_, err = readBit(reader)
		if err != nil {
			return
		}

		// Skip offset_for_non_ref_pic
		_, err = readExpGolomb(reader)
		if err != nil {
			return
		}

		// Skip offset_for_top_to_bottom_field
		_, err = readExpGolomb(reader)
		if err != nil {
			return
		}

		// Skip num_ref_frames_in_pic_order_cnt_cycle
		numRefFramesInPicOrderCntCycle, err := readExpGolomb(reader)
		if err != nil {
			return
		}

		for i := 0; i < int(numRefFramesInPicOrderCntCycle); i++ {
			// Skip offset_for_ref_frame[i]
			_, err = readExpGolomb(reader)
			if err != nil {
				return
			}
		}
	}

	// Skip num_ref_frames
	_, err = readExpGolomb(reader)
	if err != nil {
		return
	}

	// Skip gaps_in_frame_num_value_allowed_flag
	_, err = readBit(reader)
	if err != nil {
		return
	}

	// Read pic_width_in_mbs_minus1
	picWidthInMbsMinus1, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	// Read pic_height_in_map_units_minus1
	picHeightInMapUnitsMinus1, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	// Read frame_mbs_only_flag
	frameMbsOnlyFlag, err := readBit(reader)
	if err != nil {
		return
	}

	// Calculate width and height
	p.params.Width = int((picWidthInMbsMinus1 + 1) * 16)

	// Height calculation depends on frame_mbs_only_flag
	if frameMbsOnlyFlag == 1 {
		p.params.Height = int((picHeightInMapUnitsMinus1 + 1) * 16)
	} else {
		p.params.Height = int((picHeightInMapUnitsMinus1 + 1) * 16 * 2)

		// Skip mb_adaptive_frame_field_flag
		_, err = readBit(reader)
		if err != nil {
			return
		}
	}
}

// extractH265Parameters extracts video parameters from H.265 SPS
func (p *MediaParser) extractH265Parameters(spsData []byte) {
	// H.265 SPS parsing is even more complex than H.264
	// This is a very simplified implementation that may not work for all SPS formats

	if len(spsData) < 20 {
		return // Not enough data
	}

	// In H.265, the SPS structure is different and more complex
	// We'll implement a basic parser that extracts width and height

	// Skip NAL header (2 bytes in H.265)
	reader := bytes.NewReader(spsData[2:])

	// Skip sps_video_parameter_set_id
	_, err := readBits(reader, 4)
	if err != nil {
		return
	}

	// Skip sps_max_sub_layers_minus1
	spsMaxSubLayersMinus1, err := readBits(reader, 3)
	if err != nil {
		return
	}

	// Skip sps_temporal_id_nesting_flag
	_, err = readBit(reader)
	if err != nil {
		return
	}

	// Skip profile_tier_level
	skipProfileTierLevel(reader, int(spsMaxSubLayersMinus1))

	// Skip sps_seq_parameter_set_id
	_, err = readExpGolomb(reader)
	if err != nil {
		return
	}

	// Read chroma_format_idc
	chromaFormatIdc, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	if chromaFormatIdc == 3 {
		// Skip separate_colour_plane_flag
		_, err = readBit(reader)
		if err != nil {
			return
		}
	}

	// Read pic_width_in_luma_samples
	picWidthInLumaSamples, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	// Read pic_height_in_luma_samples
	picHeightInLumaSamples, err := readExpGolomb(reader)
	if err != nil {
		return
	}

	// Set width and height
	p.params.Width = int(picWidthInLumaSamples)
	p.params.Height = int(picHeightInLumaSamples)
}

// skipProfileTierLevel skips the profile_tier_level syntax structure in H.265 SPS
func skipProfileTierLevel(reader io.Reader, maxSubLayersMinus1 int) error {
	// Skip general_profile_space, general_tier_flag, general_profile_idc
	_, err := readBits(reader, 8)
	if err != nil {
		return err
	}

	// Skip general_profile_compatibility_flag[32]
	_, err = readBits(reader, 32)
	if err != nil {
		return err
	}

	// Skip general_progressive_source_flag, general_interlaced_source_flag,
	// general_non_packed_constraint_flag, general_frame_only_constraint_flag
	_, err = readBits(reader, 4)
	if err != nil {
		return err
	}

	// Skip reserved_zero_44bits
	_, err = readBits(reader, 44)
	if err != nil {
		return err
	}

	// Skip general_level_idc
	_, err = readBits(reader, 8)
	if err != nil {
		return err
	}

	// Skip sub-layer flags
	subLayerProfilePresentFlag := make([]uint64, maxSubLayersMinus1)
	subLayerLevelPresentFlag := make([]uint64, maxSubLayersMinus1)

	for i := 0; i < maxSubLayersMinus1; i++ {
		subLayerProfilePresentFlag[i], err = readBit(reader)
		if err != nil {
			return err
		}

		subLayerLevelPresentFlag[i], err = readBit(reader)
		if err != nil {
			return err
		}
	}

	if maxSubLayersMinus1 > 0 {
		// Skip reserved_zero_2bits
		for i := maxSubLayersMinus1; i < 8; i++ {
			_, err = readBits(reader, 2)
			if err != nil {
				return err
			}
		}
	}

	// Skip sub-layer profile and level info
	for i := 0; i < maxSubLayersMinus1; i++ {
		if subLayerProfilePresentFlag[i] == 1 {
			// Skip profile info
			_, err = readBits(reader, 8) // sub_layer_profile_space, sub_layer_tier_flag, sub_layer_profile_idc
			if err != nil {
				return err
			}

			_, err = readBits(reader, 32) // sub_layer_profile_compatibility_flag
			if err != nil {
				return err
			}

			_, err = readBits(reader, 4) // sub_layer constraint flags
			if err != nil {
				return err
			}

			_, err = readBits(reader, 44) // reserved_zero_44bits
			if err != nil {
				return err
			}
		}

		if subLayerLevelPresentFlag[i] == 1 {
			// Skip level info
			_, err = readBits(reader, 8) // sub_layer_level_idc
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// skipScalingList skips a scaling list in the SPS
func skipScalingList(reader io.Reader, size int) error {
	lastScale := 8
	nextScale := 8

	for i := 0; i < size; i++ {
		if nextScale != 0 {
			deltaScale, err := readExpGolomb(reader)
			if err != nil {
				return err
			}
			nextScale = (lastScale + int(deltaScale) + 256) % 256
		}

		if nextScale != 0 {
			lastScale = nextScale
		}
	}

	return nil
}

// readBit reads a single bit from the reader
func readBit(reader io.Reader) (uint64, error) {
	return readBits(reader, 1)
}

// readBits reads n bits from the reader
func readBits(reader io.Reader, n int) (uint64, error) {
	if n > 64 {
		return 0, fmt.Errorf("cannot read more than 64 bits at once")
	}

	bytes := make([]byte, (n+7)/8)
	_, err := io.ReadFull(reader, bytes)
	if err != nil {
		return 0, err
	}

	var result uint64
	for i := 0; i < len(bytes); i++ {
		result = (result << 8) | uint64(bytes[i])
	}

	// Adjust for the actual number of bits
	result >>= (len(bytes)*8 - n)

	return result, nil
}

// readExpGolomb reads an Exp-Golomb coded value from the reader
func readExpGolomb(reader io.Reader) (uint64, error) {
	// Count leading zeros
	var leadingZeros int
	for {
		bit, err := readBit(reader)
		if err != nil {
			return 0, err
		}

		if bit == 1 {
			break
		}

		leadingZeros++
	}

	// Read the rest of the code
	var result uint64 = 1
	if leadingZeros > 0 {
		bits, err := readBits(reader, leadingZeros)
		if err != nil {
			return 0, err
		}

		result = (result << leadingZeros) | bits
	}

	return result - 1, nil
}

// GetVideoParameters returns the extracted video parameters
func (p *MediaParser) GetVideoParameters() *VideoParameters {
	return p.params
}

// HasParameters returns true if the parser has extracted complete parameter sets
func (p *MediaParser) HasParameters() bool {
	return p.params.HasComplete
}

// HasSeenKeyFrame returns true if the parser has processed at least one key frame
func (p *MediaParser) HasSeenKeyFrame() bool {
	return p.hasSeenKeyFrame
}

// GetLastFrameType returns the type of the last processed frame
func (p *MediaParser) GetLastFrameType() uint8 {
	return p.lastFrameType
}

// CreateAnnexBNalUnit creates an Annex B NAL unit with start code
func CreateAnnexBNalUnit(nalType uint8, data []byte, isH265 bool) []byte {
	// Start code (4 bytes)
	result := []byte{0, 0, 0, 1}

	if isH265 {
		// H.265 NAL header (2 bytes)
		// First byte: forbidden_zero_bit(1) + nuh_reserved_zero_6bits(6) + nuh_temporal_id_plus1(1)
		// Second byte: nal_unit_type(6) + nuh_layer_id(6)
		header := []byte{
			0x01,                  // forbidden_zero_bit=0, nuh_reserved_zero_6bits=0, nuh_temporal_id_plus1=1
			(nalType << 1) & 0x7E, // nal_unit_type in upper 6 bits, nuh_layer_id=0 in lower bits
		}
		result = append(result, header...)
	} else {
		// H.264 NAL header (1 byte)
		// forbidden_zero_bit(1) + nal_ref_idc(2) + nal_unit_type(5)
		header := byte(0x60 | (nalType & 0x1F)) // nal_ref_idc=3 (11b), nal_unit_type=type
		result = append(result, header)
	}

	// NAL unit payload
	result = append(result, data...)

	return result
}

// ReadMediaFrame reads a complete media frame from the reader
func ReadMediaFrame(r io.Reader, header *FrameHeader) ([]byte, error) {
	if header.MediaFrmLen == 0 {
		return nil, ErrInvalidMediaLength
	}

	data := make([]byte, header.MediaFrmLen)
	n, err := io.ReadFull(r, data)
	if err != nil {
		return nil, err
	}

	if uint32(n) != header.MediaFrmLen {
		return nil, fmt.Errorf("%w: expected %d bytes, got %d", ErrInvalidMediaLength, header.MediaFrmLen, n)
	}

	return data, nil
}

// SetFrameHandler sets the frame handler function
func (p *MediaParser) SetFrameHandler(handler FrameHandler) {
	p.frameHandler = handler
}

// ProcessFrame processes a complete media frame and calls the frame handler if set
func (p *MediaParser) ProcessFrame(header *FrameHeader, data []byte) ([]NalUnit, error) {
	// Parse the frame to extract NAL units
	nals, err := p.ParseFrame(data, header.FrmType)
	if err != nil {
		return nil, err
	}

	// Call the frame handler if set
	if p.frameHandler != nil {
		p.frameHandler(header, nals)
	}

	return nals, nil
}
