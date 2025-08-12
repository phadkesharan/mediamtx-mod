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
		"H264, H265, G711A, G711U")

// ToStreamParams contains parameters to convert a TCP stream to a MediaMTX stream.
type ToStreamParams struct {
	MediaParser *MediaParser
	Stream      **stream.Stream
}

// ToStream maps a TCP Media Protocol stream to a MediaMTX stream.
func ToStream(params ToStreamParams) ([]*description.Media, error) {
	var medias []*description.Media

	if params.MediaParser == nil {
		return nil, errNoSupportedCodecsTo
	}

	// Handle video stream if available
	if params.MediaParser.HasVideoParameters() {
		videoMedia, err := createVideoMedia(params)
		if err != nil {
			return nil, err
		}
		medias = append(medias, videoMedia)
	}

	// Handle audio stream if available
	if params.MediaParser.HasAudioParameters() {
		audioMedia, err := createAudioMedia(params)
		if err != nil {
			return nil, err
		}
		medias = append(medias, audioMedia)
	}

	if len(medias) == 0 {
		return nil, errNoSupportedCodecsTo
	}

	return medias, nil
}

// createVideoMedia creates a video media description
func createVideoMedia(params ToStreamParams) (*description.Media, error) {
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

	// Set up frame handler based on codec type
	switch params.MediaParser.codecType {
	case CodecTypeH264:
		h264Format := videoFormat.(*format.H264)
		setupH264FrameHandler(params, media, h264Format)

	case CodecTypeH265:
		h265Format := videoFormat.(*format.H265)
		setupH265FrameHandler(params, media, h265Format)
	}

	return media, nil
}

// createAudioMedia creates an audio media description
func createAudioMedia(params ToStreamParams) (*description.Media, error) {
	var audioFormat format.Format

	// Get audio parameters from the media parser
	audioParams := params.MediaParser.GetAudioParameters()

	// Create format based on codec type
	switch audioParams.CodecType {
	case CodecTypeG711A:
		audioFormat = &format.G711{
			PayloadTyp:   8, // Standard payload type for PCMA
			MULaw:        false,
			SampleRate:   8000,
			ChannelCount: 1,
		}

	case CodecTypeG711U:
		audioFormat = &format.G711{
			PayloadTyp:   0, // Standard payload type for PCMU
			MULaw:        true,
			SampleRate:   8000,
			ChannelCount: 1,
		}

	default:
		return nil, ErrUnsupportedCodec
	}

	// Create media description
	media := &description.Media{
		Type:    description.MediaTypeAudio,
		Formats: []format.Format{audioFormat},
	}

	// Set up audio frame handler
	setupG711FrameHandler(params, media, audioFormat.(*format.G711))

	return media, nil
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

// setupG711FrameHandler sets up the handler for G.711 audio frames
func setupG711FrameHandler(params ToStreamParams, media *description.Media, audioFormat *format.G711) {
	// Create an audio frame handler that will be called when audio frames are received
	audioFrameHandler := func(header *FrameHeader, audioData []byte) {
		// Convert timestamp from frame header to PTS
		pts := int64(header.GetTimestampMS()) * int64(audioFormat.ClockRate()) / 1000

		// Write the unit to the stream
		(*params.Stream).WriteUnit(media, audioFormat, &unit.G711{
			Base: unit.Base{
				NTP: time.Now(),
				PTS: pts,
			},
			Samples: audioData,
		})
	}

	// Store the audio frame handler in the media parser
	params.MediaParser.SetAudioFrameHandler(audioFrameHandler)
}
