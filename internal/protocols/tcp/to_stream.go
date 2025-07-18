package tcp

import (
	"errors"
	"time"

	"github.com/bluenviron/gortsplib/v4/pkg/description"
	"github.com/bluenviron/gortsplib/v4/pkg/format"
	"github.com/bluenviron/mediamtx/internal/stream"
	"github.com/bluenviron/mediamtx/internal/unit"
)

var errNoSupportedCodecsTo = errors.New(
	"the stream doesn't contain any supported codec, which are currently " +
		"H264, H265")

// ToStreamParams contains parameters to convert a TCP stream to a MediaMTX stream.
type ToStreamParams struct {
	MediaParser *MediaParser
	Stream      **stream.Stream
}

// ToStream maps a TCP Media Protocol stream to a MediaMTX stream.
func ToStream(params ToStreamParams) ([]*description.Media, error) {
	var medias []*description.Media
	var videoFormat format.Format

	// Create format based on codec type
	switch params.MediaParser.codecType {
	case CodecTypeH264:
		// Extract parameters from SPS/PPS
		videoParams := params.MediaParser.GetVideoParameters()
		if !videoParams.HasComplete {
			return nil, ErrMissingParameters
		}

		videoFormat = &format.H264{
			PayloadTyp:        96,
			PacketizationMode: 1,
			SPS:               videoParams.SPSData,
			PPS:               videoParams.PPSData,
		}

	case CodecTypeH265:
		// Extract parameters from VPS/SPS/PPS
		videoParams := params.MediaParser.GetVideoParameters()
		if !videoParams.HasComplete {
			return nil, ErrMissingParameters
		}

		videoFormat = &format.H265{
			PayloadTyp: 96,
			VPS:        videoParams.VPSData,
			SPS:        videoParams.SPSData,
			PPS:        videoParams.PPSData,
		}

	default:
		return nil, ErrUnsupportedCodec
	}

	// Create media description
	media := &description.Media{
		Type:    description.MediaTypeVideo,
		Formats: []format.Format{videoFormat},
	}
	medias = append(medias, media)

	// Set up frame handler based on codec type
	switch params.MediaParser.codecType {
	case CodecTypeH264:
		h264Format := videoFormat.(*format.H264)
		setupH264FrameHandler(params, media, h264Format)

	case CodecTypeH265:
		h265Format := videoFormat.(*format.H265)
		setupH265FrameHandler(params, media, h265Format)
	}

	if len(medias) == 0 {
		return nil, errNoSupportedCodecsTo
	}

	return medias, nil
}

// setupH264FrameHandler sets up the handler for H.264 frames
func setupH264FrameHandler(params ToStreamParams, media *description.Media, videoFormat *format.H264) {
	// Create a frame handler that will be called when frames are received
	frameHandler := func(header *FrameHeader, nals []NalUnit) {
		// Convert timestamp from frame header to PTS
		pts := int64(header.GetTimestampMS()) * int64(videoFormat.ClockRate()) / 1000

		// Extract NAL units for the access unit
		var au [][]byte
		for _, nal := range nals {
			au = append(au, nal.Data)
		}

		// Write the unit to the stream
		(*params.Stream).WriteUnit(media, videoFormat, &unit.H264{
			Base: unit.Base{
				NTP: time.Now(),
				PTS: pts,
			},
			AU: au,
		})
	}

	// Store the frame handler in the media parser
	params.MediaParser.SetFrameHandler(frameHandler)
}

// setupH265FrameHandler sets up the handler for H.265 frames
func setupH265FrameHandler(params ToStreamParams, media *description.Media, videoFormat *format.H265) {
	// Create a frame handler that will be called when frames are received
	frameHandler := func(header *FrameHeader, nals []NalUnit) {
		// Convert timestamp from frame header to PTS
		pts := int64(header.GetTimestampMS()) * int64(videoFormat.ClockRate()) / 1000

		// Extract NAL units for the access unit
		var au [][]byte
		for _, nal := range nals {
			au = append(au, nal.Data)
		}

		// Write the unit to the stream
		(*params.Stream).WriteUnit(media, videoFormat, &unit.H265{
			Base: unit.Base{
				NTP: time.Now(),
				PTS: pts,
			},
			AU: au,
		})
	}

	// Store the frame handler in the media parser
	params.MediaParser.SetFrameHandler(frameHandler)
}
