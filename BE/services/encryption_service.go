package services

import "be/utils"

func EncryptAndUpload(data []byte, filename string) (string, error) {
	key, err := utils.LoadEncryptionKey()
	if err != nil {
		return "", err
	}

	encrypted, err := utils.EncryptAES(data, key)
	if err != nil {
		return "", err
	}

	return UploadToPinata(filename, encrypted)
}
