package kms

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// KMS_KEY_ALIAS es la clave de test de la cuenta de las credenciales en uso;
// por alias para no fijar el id de una clave de una cuenta puntual.
const KMS_KEY_ALIAS = "alias/aludrey-dev-libs-test"

func TestKMSE2E(t *testing.T) {
	texto := "HELLO WORLD"
	ciphertext, err := EncryptWithKMSkey(KMS_KEY_ALIAS, "us-east-2", []byte(texto))
	assert.NoError(t, err)
	decrypted, err := DecryptWithKMSkey(KMS_KEY_ALIAS, "us-east-2", ciphertext)
	assert.NoError(t, err)

	assert.NotEmpty(t, ciphertext)
	assert.Equal(t, texto, string(decrypted))
}
