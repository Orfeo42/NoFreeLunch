package testserver

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/moby/moby/api/types/container"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Orfeo42/NoFreeLunch/internal/config"
)

const (
	garageImage         = "dxflrs/garage:v2.6.0"
	garageNamePrefix    = namePrefix + "garage-"
	garagePort          = "3900/tcp"
	garageRegion        = "garage"
	garageBinary        = "/garage"
	garageConfigTarget  = "/etc/garage.toml"
	garageBucketCommand = "bucket"
	garageDefaultBucket = "default"
	garageKeyPrefix     = "GK"
	garageKeyLength     = 24
	bucketPrefix        = "test-"
)

func NewBucket(t *testing.T) config.S3 {
	t.Helper()
	if testing.Short() {
		t.Skip("integration test needs garage")
	}
	name := garageNamePrefix + testcontainers.GenericLabels()[sessionLabel]
	digest := sha256.Sum256([]byte(name))
	secret := hex.EncodeToString(digest[:])
	keyID := garageKeyPrefix + secret[:garageKeyLength]
	_, source, _, ok := runtime.Caller(0)
	require.True(t, ok)
	configFile := filepath.Join(filepath.Dir(source), "..", "..", "..", "infra", "garage", "garage.toml")

	server, err := testcontainers.Run(t.Context(), garageImage,
		testcontainers.WithReuseByName(name),
		testcontainers.WithExposedPorts(garagePort),
		testcontainers.WithEnv(map[string]string{
			"GARAGE_RPC_SECRET":         secret,
			"GARAGE_DEFAULT_ACCESS_KEY": keyID,
			"GARAGE_DEFAULT_SECRET_KEY": secret,
			"GARAGE_DEFAULT_BUCKET":     garageDefaultBucket,
		}),
		testcontainers.WithHostConfigModifier(func(host *container.HostConfig) {
			host.Binds = append(host.Binds, configFile+":"+garageConfigTarget+":ro")
		}),
		testcontainers.WithCmd(garageBinary, "server", "--single-node", "--default-bucket"),
		testcontainers.WithWaitStrategy(
			wait.ForExec([]string{garageBinary, garageBucketCommand, "info", garageDefaultBucket}),
			wait.ForHTTP("/").WithPort(garagePort).WithStatusCodeMatcher(func(status int) bool {
				return status == http.StatusForbidden
			}),
		),
	)
	require.NoError(t, err)
	host, err := server.Host(t.Context())
	require.NoError(t, err)
	port, err := server.MappedPort(t.Context(), garagePort)
	require.NoError(t, err)

	bucket := bucketPrefix + strings.ToLower(rand.Text())
	for _, command := range [][]string{
		{garageBinary, garageBucketCommand, "create", bucket},
		{garageBinary, garageBucketCommand, "allow", "--read", "--write", bucket, "--key", keyID},
	} {
		code, _, err := server.Exec(t.Context(), command)
		require.NoError(t, err)
		require.Zero(t, code, command)
	}

	return config.S3{
		Host:            host,
		Port:            port.Num(),
		Region:          garageRegion,
		AccessKeyID:     keyID,
		SecretAccessKey: secret,
		Bucket:          bucket,
	}
}
