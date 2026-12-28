module github.com/ekiametis91/fintech-platform-kit/pkg/broker/kafka

go 1.26.0

require (
	github.com/ekiametis91/fintech-platform-kit/pkg/events v0.0.0
	github.com/google/uuid v1.6.0
	github.com/segmentio/kafka-go v0.4.51
)

require (
	github.com/klauspost/compress v1.15.9 // indirect
	github.com/pierrec/lz4/v4 v4.1.15 // indirect
)

replace github.com/ekiametis91/fintech-platform-kit/pkg/events => ../../events
