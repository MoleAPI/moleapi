package relayconvert

import (
	"context"
	"testing"

	"github.com/QuantumNous/new-api/relaykit/dto"
	"github.com/QuantumNous/new-api/relaykit/relayconvert/convmeta"
	"github.com/QuantumNous/new-api/relaykit/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOpenAIToGeminiPreservesVerifiedFileURLs(t *testing.T) {
	request := dto.GeneralOpenAIRequest{
		Model: "gemini-3.8-flash",
		Messages: []dto.Message{{
			Role: "user",
			Content: []dto.MediaContent{
				{Type: dto.ContentTypeText, Text: "describe this video"},
				{Type: dto.ContentTypeFile, File: &dto.MessageFile{
					FileName: "sample.mp4",
					FileData: "https://example.test/sample.mp4?token=abc",
				}},
			},
		}},
	}

	withoutURLPassthrough, err := OpenAIChatRequestToGeminiGenerateContent(context.Background(), request, &convmeta.Values{})
	require.NoError(t, err)
	assert.NotNil(t, withoutURLPassthrough.Contents[0].Parts[1].InlineData)
	assert.Nil(t, withoutURLPassthrough.Contents[0].Parts[1].FileData)

	withURLPassthrough, err := OpenAIChatRequestToGeminiGenerateContent(context.Background(), request, &convmeta.Values{
		Options: &convmeta.Options{Gemini: convmeta.GeminiOptions{PreserveFileURLs: true}},
	})
	require.NoError(t, err)
	assert.Nil(t, withURLPassthrough.Contents[0].Parts[1].InlineData)
	assert.Equal(t, &dto.GeminiFileData{
		MimeType: "video/mp4",
		FileUri:  "https://example.test/sample.mp4?token=abc",
	}, withURLPassthrough.Contents[0].Parts[1].FileData)
}

func TestOpenAIFileURLTokenMetadataRecognizesVideo(t *testing.T) {
	request := dto.GeneralOpenAIRequest{
		Messages: []dto.Message{{
			Role: "user",
			Content: []dto.MediaContent{{
				Type: dto.ContentTypeFile,
				File: &dto.MessageFile{FileData: "https://example.test/sample.webm"},
			}},
		}},
	}

	meta := request.GetTokenCountMeta()
	require.Len(t, meta.Files, 1)
	assert.Equal(t, types.FileTypeVideo, meta.Files[0].FileType)
}
