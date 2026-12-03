package hooks

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestAnEventIsTitledAsAPersonNamesIt(t *testing.T) {
	for event, want := range map[string]string{
		"TEST":                                  "Test notification",
		"SUBSCRIBED/INITIAL_BUY":                "Subscribed: initial buy",
		"appStoreVersionAppVersionStateUpdated": "App version state changed",
		"SOMETHING_NEW":                         "Something new",
		"somethingNewUpdated":                   "Something new updated",
	} {
		if got := Title(event); got != want {
			t.Errorf("Title(%q) = %q, want %q", event, got, want)
		}
	}
}

// unsigned is a JWS whose claims are claims; reading never checks the signature.
func unsigned(claims any) string {
	raw, _ := json.Marshal(claims)
	return "eyJhbGciOiJFUzI1NiJ9." + base64.RawURLEncoding.EncodeToString(raw) + ".c2ln"
}

// A notification says what was bought, for how much and until when, before what it said.
func TestANotificationIsMailedAsWhatHappenedToWhichApp(t *testing.T) {
	body, _ := json.Marshal(map[string]string{"signedPayload": unsigned(map[string]any{
		"notificationType": "SUBSCRIBED",
		"subtype":          "INITIAL_BUY",
		"data": map[string]any{
			"bundleId":    "com.acme.seeit",
			"environment": "Sandbox",
			"status":      1,
			"signedTransactionInfo": unsigned(map[string]any{
				"productId": "seeit.pro.yearly", "price": 29990, "currency": "USD",
				"purchaseDate": 1794801884901, "expiresDate": 1826337884901,
				"transactionId": "2000000123", "originalTransactionId": "2000000123",
				"type": "Auto-Renewable Subscription", "storefront": "USA",
			}),
			"signedRenewalInfo": unsigned(map[string]any{"autoRenewStatus": 1, "autoRenewProductId": "seeit.pro.yearly"}),
		},
	})})
	at := time.Date(2026, 11, 16, 4, 4, 0, 0, time.UTC)
	subject, text := Letter(Describe(body), body, About{App: "SeeIt", Via: "Notifications", ProvenBy: ByApple, Received: at})

	if subject != "Subscribed: initial buy · SeeIt (Sandbox)" {
		t.Errorf("subject = %q", subject)
	}
	for _, line := range []string{
		"Event: Subscribed: initial buy\n",
		"App: SeeIt (com.acme.seeit)\n",
		"Environment: Sandbox\n",
		"Product: seeit.pro.yearly\n",
		"Type: Auto-Renewable Subscription\n",
		"Price: 29.99 USD\n",
		"Purchased: 2026-11-16 04:04 UTC\n",
		"Status: active\n",
		"Auto-renew: on\n",
		"Storefront: USA\n",
		"Transaction: 2000000123\n",
		"Received: 2026-11-16 04:04 UTC\n",
		"Address: Notifications\n",
		"Signed: by Apple\n",
		"A customer subscribed",
		"with Apple's signed parts opened up",
		`"productId": "seeit.pro.yearly"`,
	} {
		if !strings.Contains(text, line) {
			t.Errorf("no %q in:\n%s", line, text)
		}
	}
	if !strings.HasPrefix(text, "Event: ") || strings.Contains(text, "Original transaction") || strings.Contains(text, "Renews to") {
		t.Errorf("text =\n%s", text)
	}
}

// A price in another currency is said in dollars too, at the rate last read; one in dollars, or
// in a currency with no rate, as it is.
func TestAPriceIsSaidInDollarsToo(t *testing.T) {
	price := func(amount float64, currency string) Delivery {
		body, _ := json.Marshal(map[string]string{"signedPayload": unsigned(map[string]any{
			"notificationType": "ONE_TIME_CHARGE",
			"data": map[string]any{
				"bundleId":              "com.acme.wengi",
				"signedTransactionInfo": unsigned(map[string]any{"productId": "coins", "price": amount, "currency": currency}),
			},
		})})
		return Describe(body)
	}
	rates := map[string]float64{"CNY": 6.65, "JPY": 150}
	for _, c := range []struct {
		d     Delivery
		rates map[string]float64
		want  string
	}{
		{price(38000, "CNY"), rates, "38 CNY ~$5.71"},
		{price(250000000, "JPY"), rates, "250000 JPY ~$1,666.67"},
		{price(29990, "USD"), rates, "29.99 USD"},
		{price(38000, "CNY"), nil, "38 CNY"},
		{price(9000, "EUR"), rates, "9 EUR"},
	} {
		got := ""
		for _, f := range Facts(c.d, About{PerUSD: c.rates}) {
			if f.Label == "Price" {
				got = strings.TrimSpace(f.Value + " ~" + f.USD)
				if f.USD == "" {
					got = f.Value
				}
			}
		}
		if got != c.want {
			t.Errorf("price = %q, want %q", got, c.want)
		}
	}
	// A letter says the dollars in brackets after it.
	d := price(38000, "CNY")
	if _, text := Letter(d, nil, About{PerUSD: rates}); !strings.Contains(text, "Price: 38 CNY (~$5.71)\n") {
		t.Errorf("letter =\n%s", text)
	}
}

// A webhook's state change is said as before and after, and the subject says where it got to.
func TestAWebhookIsMailedAsTheStateItMovedTo(t *testing.T) {
	body := []byte(`{"data":{"type":"appStoreVersionAppVersionStateUpdated","id":"7c81","version":1,
		"attributes":{"newValue":"READY_FOR_SALE","oldValue":"PENDING_DEVELOPER_RELEASE","timestamp":"2026-11-16T05:00:52.745Z"},
		"relationships":{"instance":{"data":{"type":"appStoreVersions","id":"ad7e"}}}}}`)
	subject, text := Letter(Describe(body), body, About{Via: "Dots: App Store Connect", ProvenBy: BySecret, Received: time.Now()})

	if subject != "App version state changed: Ready for sale · Dots: App Store Connect" {
		t.Errorf("subject = %q", subject)
	}
	for _, line := range []string{
		"Event: App version state changed\n",
		"State: Pending developer release → Ready for sale\n",
		"At: 2026-11-16 05:00 UTC\n",
		"Signed: with the address's secret\n",
		"What it said:\n",
	} {
		if !strings.Contains(text, line) {
			t.Errorf("no %q in:\n%s", line, text)
		}
	}
	if strings.Contains(text, "App: ") || strings.Contains(text, "Environment") {
		t.Errorf("a webhook said an app or an environment:\n%s", text)
	}
}
