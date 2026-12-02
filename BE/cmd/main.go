package main

import (
	"github.com/joho/godotenv"

	"be/config"
	"be/routes"
	"be/services"
	"be/utils"
)

func main() {
	_ = godotenv.Load()

	// init structured logger
	utils.InitLogger()

	// fail fast if required security secrets are not configured
	if err := utils.MustValidateJWTSecret(); err != nil {
		utils.Logger.Fatalf("startup failed: %v", err)
	}
	if _, err := utils.LoadEncryptionKey(); err != nil {
		utils.Logger.Fatalf("startup failed: %v", err)
	}

	config.InitBlockchain()
	services.InitPatientAccessChecker()

	// init firebase/firestore when available
	firebaseApp := config.InitFirebase()
	if firebaseApp != nil {
		config.InitFirestore(firebaseApp)
	}

	r, err := routes.NewRouter()
	if err != nil {
		utils.Logger.Fatalf("startup failed: %v", err)
	}

	port := utils.GetEnv("PORT", "8080")
	utils.Logger.Infof("🚀 Backend running at :%s", port)
	if err := routes.NewServer(":"+port, r).ListenAndServe(); err != nil {
		utils.Logger.Fatalf("server stopped: %v", err)
	}
}
