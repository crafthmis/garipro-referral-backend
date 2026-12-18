package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"referral.garipro.com/auth"
	"referral.garipro.com/config"
	"referral.garipro.com/db"
	"referral.garipro.com/routes"
	"referral.garipro.com/services"
	"referral.garipro.com/utils"
)

func main() {
	envFlag := flag.String("env", "", "Environment mode: development, production")
	portFlag := flag.String("port", "", "Port number to run server on")
	flag.Parse()

	if *envFlag != "" {
		os.Setenv("GO_ENV", *envFlag)
	}
	if *portFlag != "" {
		os.Setenv("PORT", *portFlag)
	}

	fmt.Println("=========================================")
	fmt.Println("     GariPro Referral Platform Server    ")
	fmt.Println("=========================================")

	if err := config.EnvSetup(); err != nil {
		log.Fatalf("Error setting up environment: %v", err)
	}
	fmt.Printf("✓ Current environment: %s\n", os.Getenv("GO_ENV"))

	if err := db.DatabaseInit(); err != nil {
		log.Fatalf("Error connecting to database: %v", err)
	}
	fmt.Printf("✓ Database successfully connected: %s\n", os.Getenv("POSTGRES_DB"))

	db.InitializeEncryption()
	if err := db.EncryptionActive(); err != nil {
		log.Fatalf("Encryption is not active (check ENCRYPTION_KEY and ENCRYPTION_IV): %v", err)
	}
	fmt.Println("✓ Encryption system initialized successfully")

	if os.Getenv(auth.OTPTestCodeKey) != "" {
		if auth.OTPTestCode() != "" {
			fmt.Println("WARN: OTP_TEST_CODE is active: sign-in uses a fixed code and sends no email or SMS (development only)")
		} else {
			fmt.Println("WARN: OTP_TEST_CODE is set but ignored (needs GO_ENV=development and exactly six digits)")
		}
	}

	// Stuck-payment alerts go out through the shared SMTP sender.
	services.SetStuckAlertSender(auth.SendEmail)

	// A completed course category payment marks its purchase paid (also when the reconciler repairs it).
	services.RegisterPurchaseFulfilmentHook()

	// Background jobs stop together with this context.
	jobsCtx, stopJobs := context.WithCancel(context.Background())
	go services.StartMpesaReconciler(jobsCtx)
	fmt.Println("✓ M-Pesa payment reconciler started")
	go services.StartMpesaStuckWatch(jobsCtx)
	fmt.Println("✓ M-Pesa stuck-payment watch started")
	go services.StartCommissionSweep(jobsCtx)
	fmt.Println("✓ Commission sweep started")
	go services.StartPayoutBatch(jobsCtx)
	fmt.Println("✓ Friday payout batch job started")

	if os.Getenv("GO_ENV") == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	router := gin.New()
	// Only these addresses (the reverse proxy, e.g. Caddy) may set the client address through X-Forwarded-For;
	// empty means none, so the socket address is the client. The rate limit on a public route relies on it.
	proxies := []string{}
	for _, p := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			proxies = append(proxies, p)
		}
	}
	if err := router.SetTrustedProxies(proxies); err != nil {
		log.Fatalf("Invalid TRUSTED_PROXIES: %v", err)
	}
	router.Use(gin.Logger())
	router.Use(gin.Recovery())
	router.Use(utils.CORSMiddleware(os.Getenv("CORS_ALLOWED_DOMAIN")))

	routes.SetupRouter(router)
	fmt.Println("✓ API routes configured successfully")

	port := os.Getenv("PORT")
	if port == "" {
		port = "3610"
	}
	srv := &http.Server{Addr: fmt.Sprintf(":%s", port), Handler: router}

	go func() {
		fmt.Printf("✓ Server started successfully on port %s\n", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("Shutting down server...")
	stopJobs()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatal("Server forced to shutdown:", err)
	}
	fmt.Println("Server exited gracefully")
}
