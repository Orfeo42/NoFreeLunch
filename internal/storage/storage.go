package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	smithyhttp "github.com/aws/smithy-go/transport/http"

	"github.com/Orfeo42/NoFreeLunch/internal/apperr"
	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	endpointScheme = "http://"
	maxAttempts    = 2
	requestTimeout = 10 * time.Second
	maxObjectBytes = 8 << 20
)

type Store struct {
	client *s3.Client
	bucket string
}

func New(cfg config.S3) *Store {
	client := s3.New(s3.Options{
		Region:           cfg.Region,
		BaseEndpoint:     aws.String(endpointScheme + net.JoinHostPort(cfg.Host, strconv.Itoa(int(cfg.Port)))),
		UsePathStyle:     true,
		Credentials:      credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		RetryMaxAttempts: maxAttempts,
	})
	return &Store{client: client, bucket: cfg.Bucket}
}

func (s *Store) Put(ctx context.Context, key, mediaType string, content []byte) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(s.bucket),
		Key:         aws.String(key),
		Body:        bytes.NewReader(content),
		ContentType: aws.String(mediaType),
	})
	if err != nil {
		return apperr.Wrap(errors.Join(failureCode(err), err), "put object", slog.String("key", key))
	}
	return nil
}

func (s *Store) Get(ctx context.Context, key string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	output, err := s.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(s.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		return nil, apperr.Wrap(errors.Join(failureCode(err), err), "get object", slog.String("key", key))
	}
	content, err := io.ReadAll(io.LimitReader(output.Body, maxObjectBytes+1))
	if err := errors.Join(err, output.Body.Close()); err != nil {
		return nil, apperr.Wrap(errors.Join(apperr.ErrStorageUnavailable, err), "read object", slog.String("key", key))
	}
	if len(content) > maxObjectBytes {
		return nil, apperr.New(apperr.ErrInternal, "object larger than the read limit", slog.String("key", key))
	}
	return content, nil
}

func failureCode(err error) apperr.CodeError {
	response, answered := errors.AsType[*smithyhttp.ResponseError](err)
	if answered && response.HTTPStatusCode() >= http.StatusBadRequest &&
		response.HTTPStatusCode() < http.StatusInternalServerError {
		return apperr.ErrInternal
	}
	return apperr.ErrStorageUnavailable
}
