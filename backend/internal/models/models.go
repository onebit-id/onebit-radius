package models

type PppoeProfile struct {
	ID               int64   `json:"id"`
	Name             string  `json:"name"`
	Price            float64 `json:"price"`
	LocalAddress     string  `json:"localAddress"`
	RemotePool       string  `json:"remotePool"`
	RateLimit        string  `json:"rateLimit"`
	Status           string  `json:"status"`
	TenantID         *int64  `json:"tenantId"`
	TenantName       *string `json:"tenantName,omitempty"`
	NasID            *int64  `json:"nasId"`
	NasName          *string `json:"nasName"`
	IsolirProfileID  *int64  `json:"isolirProfileId"`
}

type HotspotProfile struct {
	ID              int64   `json:"id"`
	Name            string  `json:"name"`
	Price           float64 `json:"price"`
	RateLimit       string  `json:"rateLimit"`
	Status          string  `json:"status"`
	TenantID        *int64  `json:"tenantId"`
	TenantName      *string `json:"tenantName,omitempty"`
	NasID           *int64  `json:"nasId"`
	NasName         *string `json:"nasName"`
	ValiditySeconds int     `json:"validitySeconds"`
	SharedUsers     int     `json:"sharedUsers"`
	QuotaBytes      int64   `json:"quotaBytes"`
}

type PppoeUser struct {
	ID              int64   `json:"id"`
	Username        string  `json:"username"`
	Password        string  `json:"password,omitempty"`
	ProfileID       *int64  `json:"profileId"`
	Profile         string  `json:"profile"`
	IPAddress       *string `json:"ipAddress"`
	FramedIPAddress *string `json:"framedIpAddress"`
	Status          string  `json:"status"`
	Enabled         *bool   `json:"enabled"`
	LastLogin       *string `json:"lastLogin"`
	TenantID        *int64  `json:"tenantId"`
	TenantName      *string `json:"tenantName,omitempty"`

	FullName       *string  `json:"fullName"`
	Email          *string  `json:"email"`
	PhoneNumber    *string  `json:"phoneNumber"`
	Address        *string  `json:"address"`
	CustomerStatus string   `json:"customerStatus"`
	BillingDueDay  int      `json:"billingDueDay"`
	AutoIsolate    *bool    `json:"autoIsolate"`
	ActivatedAt    *string  `json:"activatedAt"`
	OdpID          *int64   `json:"odpId"`
	OdpName        *string  `json:"odpName,omitempty"`
	Lat            *float64 `json:"lat"`
	Lng            *float64 `json:"lng"`
}

type ODP struct {
	ID         int64    `json:"id"`
	TenantID   *int64   `json:"tenantId"`
	TenantName *string  `json:"tenantName,omitempty"`
	PopID      *int64   `json:"popId"`
	PopName    *string  `json:"popName,omitempty"`
	Name       string   `json:"name"`
	Capacity   int      `json:"capacity"`
	UsedPorts  int      `json:"usedPorts"`
	Status     string   `json:"status"`
	Address    string   `json:"address"`
	Notes      string   `json:"notes"`
	Lat        *float64 `json:"lat"`
	Lng        *float64 `json:"lng"`
	CreatedAt  string   `json:"createdAt,omitempty"`
	UpdatedAt  string   `json:"updatedAt,omitempty"`
}

type IPPool struct {
	ID         int64   `json:"id"`
	Name       string  `json:"name"`
	Gateway    *string `json:"gateway"`
	RangeStart string  `json:"rangeStart"`
	RangeEnd   string  `json:"rangeEnd"`
	Total      int     `json:"total"`
	Used       int     `json:"used"`
	TenantID   *int64  `json:"tenantId"`
	TenantName *string `json:"tenantName,omitempty"`
	NasID      *int64  `json:"nasId"`
	NasName    *string `json:"nasName,omitempty"`
}

type NAS struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	IPAddress   string  `json:"ipAddress"`
	Type        string  `json:"type"`
	Secret      string  `json:"secret"`
	Status      string  `json:"status"`
	Enabled     *bool   `json:"enabled"`
	TenantID    *int64  `json:"tenantId"`
	TenantName  *string `json:"tenantName,omitempty"`
	APIUsername *string `json:"apiUsername"`
	APIPassword *string `json:"apiPassword"`
	APIPort     *int    `json:"apiPort"`
}

type Tenant struct {
	ID                  int64   `json:"id"`
	Name                string  `json:"name"`
	Status              string  `json:"status"`
	GlobalPppoePassword *string `json:"globalPppoePassword"`
	AutoIsolirEnabled   *bool   `json:"autoIsolirEnabled"`
	IsolirGraceDays     *int    `json:"isolirGraceDays"`

	BrandName *string `json:"brandName"`
	Logo      *string `json:"logo"` // data URL (image/png|jpeg|svg+xml|webp)
	Address   *string `json:"address"`
	City      *string `json:"city"`
	Phone     *string `json:"phone"`
	Email     *string `json:"email"`
	Website    *string `json:"website"`
	TaxID      *string `json:"taxId"`
	PpnEnabled bool    `json:"ppnEnabled"`
	PpnRate    float64 `json:"ppnRate"`
	CreatedAt  *string `json:"createdAt,omitempty"`
}

type AdminUser struct {
	ID                 int64   `json:"id"`
	Username           string  `json:"username"`
	Email              string  `json:"email"`
	Password           string  `json:"password,omitempty"`
	Role               string  `json:"role"`
	TenantID           *int64  `json:"tenantId"`
	TenantName         *string `json:"tenantName,omitempty"`
	Enabled            *bool   `json:"enabled"`
	MustChangePassword bool    `json:"mustChangePassword"`
}

type Invoice struct {
	ID               int64    `json:"id"`
	InvoiceNumber    string   `json:"invoiceNumber"`
	TenantID         int64    `json:"tenantId"`
	TenantName       *string  `json:"tenantName,omitempty"`
	TenantBrandName  *string  `json:"tenantBrandName,omitempty"`
	TenantLogo       *string  `json:"tenantLogo,omitempty"`
	TenantAddress    *string  `json:"tenantAddress,omitempty"`
	TenantCity       *string  `json:"tenantCity,omitempty"`
	TenantPhone      *string  `json:"tenantPhone,omitempty"`
	TenantEmail      *string  `json:"tenantEmail,omitempty"`
	TenantWebsite    *string  `json:"tenantWebsite,omitempty"`
	TenantTaxID      *string  `json:"tenantTaxId,omitempty"`
	UserID           int64    `json:"userId"`
	Username         string   `json:"username"`
	CustomerName     string   `json:"customerName"`
	PhoneNumber      *string  `json:"phoneNumber"`
	ProfileID        *int64   `json:"profileId"`
	ProfileName      string   `json:"profileName"`
	Subtotal         float64  `json:"subtotal"`
	PpnRate          float64  `json:"ppnRate"`
	PpnAmount        float64  `json:"ppnAmount"`
	Amount           float64  `json:"amount"`
	Status           string   `json:"status"` // UNPAID, PAID, OVERDUE, CANCELLED
	PeriodStart      string   `json:"periodStart"`
	PeriodEnd        string   `json:"periodEnd"`
	DueDate          string   `json:"dueDate"`
	PaidAt           *string  `json:"paidAt"`
	PaymentMethod    *string  `json:"paymentMethod"`
	PaymentReference *string  `json:"paymentReference"`
	Notes            *string  `json:"notes"`
	PGProvider       *string  `json:"pgProvider"`
	PGReference      *string  `json:"pgReference"`
	PGPayCode        *string  `json:"pgPayCode"`
	PGCheckoutURL    *string  `json:"pgCheckoutUrl"`
	PGFee            *float64 `json:"pgFee"`
	PGTotalAmount    *float64 `json:"pgTotalAmount"`
	PGExpiredAt      *string  `json:"pgExpiredAt"`
	CreatedAt        string   `json:"createdAt"`
	UpdatedAt        string   `json:"updatedAt"`
}

type RadAcct struct {
	RadAcctID        int64   `json:"radAcctId"`
	AcctSessionID    string  `json:"acctSessionId"`
	AcctUniqueID     string  `json:"acctUniqueId"`
	Username         string  `json:"username"`
	CustomerName     string  `json:"customerName"`
	NASIPAddress     string  `json:"nasIpAddress"`
	FramedIPAddress  *string `json:"framedIpAddress"`
	CallingStationID *string `json:"callingStationId"`
	CalledStationID  *string `json:"calledStationId"`
	AcctStartTime    string  `json:"acctStartTime"`
	AcctUpdateTime   *string `json:"acctUpdateTime"`
	AcctStopTime     *string `json:"acctStopTime"`
	AcctSessionTime  int64   `json:"acctSessionTime"`
	AcctInputOctets  int64   `json:"acctInputOctets"`
	AcctOutputOctets int64   `json:"acctOutputOctets"`
	TerminateCause   *string `json:"terminateCause"`
	IsActive         bool    `json:"isActive"`
	TenantID         int64   `json:"tenantId"`
	TenantName       *string `json:"tenantName,omitempty"`
}

type HotspotVoucher struct {
	ID              int64   `json:"id"`
	Code            string  `json:"code"`
	Password        string  `json:"password"`
	ProfileID       int64   `json:"profileId"`
	ProfileName     string  `json:"profileName"`
	RateLimit       string  `json:"rateLimit"`
	ValiditySeconds int     `json:"validitySeconds"`
	BatchID         string  `json:"batchId"`
	Price           float64 `json:"price"`
	Status          string  `json:"status"` // NEW, ACTIVE, EXPIRED, USED
	FirstLogin      *string `json:"firstLogin"`
	LastLogin       *string `json:"lastLogin"`
	ExpiresAt       *string `json:"expiresAt"`
	UptimeUsed      int64   `json:"uptimeUsed"`
	BytesIn         int64   `json:"bytesIn"`
	BytesOut        int64   `json:"bytesOut"`
	TenantID        int64   `json:"tenantId"`
	TenantName      *string `json:"tenantName,omitempty"`
	CreatedAt       string  `json:"createdAt"`
}

type HotspotBatch struct {
	BatchID     string  `json:"batchId"`
	ProfileID   int64   `json:"profileId"`
	ProfileName string  `json:"profileName"`
	Price       float64 `json:"price"`
	Count       int     `json:"count"`
	CreatedAt   string  `json:"createdAt"`
}

type PaymentGatewayConfig struct {
	ID            int64  `json:"id"`
	TenantID      int64  `json:"tenantId"`
	Provider      string `json:"provider"` // tripay, midtrans, xendit, duitku
	IsActive      bool   `json:"isActive"`
	IsProduction  bool   `json:"isProduction"`
	MerchantCode  string `json:"merchantCode"`
	APIKey        string `json:"apiKey"`
	PrivateKey    string `json:"privateKey"`
	ClientKey     string `json:"clientKey"`
	FeeBorneBy    string `json:"feeBorneBy"` // customer, merchant
	CallbackToken string `json:"callbackToken"`
	WebhookURL    string `json:"webhookUrl,omitempty"`
	CreatedAt     string `json:"createdAt"`
	UpdatedAt     string `json:"updatedAt"`
}

type PaymentChannel struct {
	Code        string  `json:"code"`        // e.g. "QRIS", "BCAVA", "BRIVA"
	Name        string  `json:"name"`        // e.g. "QRIS (Semua E-Wallet & Mobile Banking)"
	Group       string  `json:"group"`       // "QRIS", "Virtual Account", "E-Wallet"
	IconURL     string  `json:"iconUrl"`     // Icon url/logo
	FeeFlat     float64 `json:"feeFlat"`     // Flat fee (e.g. Rp 3000)
	FeePercent  float64 `json:"feePercent"`  // Percent fee (e.g. 0.7%)
	TotalFee    float64 `json:"totalFee"`    // Calculated fee for this invoice
	TotalAmount float64 `json:"totalAmount"` // Calculated final amount
	Active      bool    `json:"active"`
}

type PaymentTransactionResponse struct {
	Success       bool    `json:"success"`
	Message       string  `json:"message"`
	InvoiceNumber string  `json:"invoiceNumber"`
	Reference     string  `json:"reference"`
	Provider      string  `json:"provider"`
	PaymentMethod string  `json:"paymentMethod"`
	PayCode       string  `json:"payCode"`      // QR string or Virtual Account number
	QRImageURL    string  `json:"qrImageUrl"`   // QR code image URL if provided
	CheckoutURL   string  `json:"checkoutUrl"`  // Provider hosted checkout URL
	BaseAmount    float64 `json:"baseAmount"`
	Fee           float64 `json:"fee"`
	TotalAmount   float64 `json:"totalAmount"`
	ExpiresAt     string  `json:"expiresAt"`
	Instructions  []string`json:"instructions"`
}



