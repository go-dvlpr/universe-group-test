package nats

import natsgo "github.com/nats-io/nats.go"

type metadataStringSelector int

const (
	metadataStream metadataStringSelector = iota
	metadataConsumer
)

func metadataString(metadata *natsgo.MsgMetadata, selector metadataStringSelector) string {
	if metadata == nil {
		return ""
	}

	switch selector {
	case metadataStream:
		return metadata.Stream
	case metadataConsumer:
		return metadata.Consumer
	default:
		return ""
	}
}

type metadataSequenceSelector int

const (
	metadataStreamSequence metadataSequenceSelector = iota
	metadataConsumerSequence
)

func metadataSequence(metadata *natsgo.MsgMetadata, selector metadataSequenceSelector) uint64 {
	if metadata == nil {
		return 0
	}

	switch selector {
	case metadataStreamSequence:
		return metadata.Sequence.Stream
	case metadataConsumerSequence:
		return metadata.Sequence.Consumer
	default:
		return 0
	}
}

func metadataDeliveries(metadata *natsgo.MsgMetadata) uint64 {
	if metadata == nil {
		return 0
	}

	return metadata.NumDelivered
}
