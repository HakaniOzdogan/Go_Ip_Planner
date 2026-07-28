package main

import (
	"log"
	"net/http"

	"go-ip-calculator/backend/internal/config"
	"go-ip-calculator/backend/internal/database"
	"go-ip-calculator/backend/internal/repository"
	"go-ip-calculator/backend/internal/service"
	httpapi "go-ip-calculator/backend/internal/transport/httpapi"
)

func main() {
	cfg := config.Load()

	db, err := database.Open(cfg.DatabaseDriver, cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	repo := repository.NewGormCalculationRepository(db)
	calculationService := service.NewCalculationService(repo, cfg.MaxSubnetResults, cfg.CalculationHistoryEnabled)
	sshProfileRepo := repository.NewGormSSHProfileRepository(db)
	sshProfileService, err := service.NewSSHProfileService(sshProfileRepo, cfg.DatabaseDSN)
	if err != nil {
		log.Fatalf("init ssh profile service: %v", err)
	}
	planningService := service.NewPlanningService(cfg.MaxSubnetResults)
	portCheckService := service.NewPortCheckService()
	networkScanService := service.NewNetworkScanService(portCheckService)
	sslCheckService := service.NewSslCheckService()
	dnsCheckService := service.NewDnsCheckService()
	whoisService := service.NewWhoisService()
	mailSenderService := service.NewMailSenderService()
	mailReceiverService := service.NewMailReceiverService()
	firewallService := service.NewFirewallService()
	idsService := service.NewIDSService()
	bulkPortAuditService := service.NewBulkPortAuditService(sshProfileService)
	packetCaptureService := service.NewPacketCaptureService()
	packetSenderService := service.NewPacketSenderService()

	router := httpapi.NewRouter(httpapi.Dependencies{
		CalculationService:   calculationService,
		PlanningService:      planningService,
		PortCheckService:     portCheckService,
		NetworkScanService:   networkScanService,
		SslCheckService:      sslCheckService,
		DnsCheckService:      dnsCheckService,
		WhoisService:         whoisService,
		MailSenderService:    mailSenderService,
		MailReceiverService:  mailReceiverService,
		FirewallService:      firewallService,
		IDSService:           idsService,
		BulkPortAuditService: bulkPortAuditService,
		SSHProfileService:    sshProfileService,
		PacketCaptureService: packetCaptureService,
		PacketSenderService:  packetSenderService,
		AllowedOrigins:       cfg.CORSAllowedOrigins,
	})

	log.Printf("api listening on :%s", cfg.HTTPPort)
	if err := http.ListenAndServe(":"+cfg.HTTPPort, router); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
