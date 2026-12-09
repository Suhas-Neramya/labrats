package ebmd

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

// Input is the certificate request, and the JSON Schema of ebmd_request_certificate
// is inferred from it. Only NIC and phone are protected fields: masking can
// recognise those, and the form posts them straight to the backend.
type Input struct {
	CertificateType    string `json:"certificate_type"`
	DeliveryType       string `json:"delivery_type"`
	RequesterName      string `json:"requester_name"`
	NIC                string `json:"nic"`
	Phone              string `json:"phone_number"`
	RegisteredDistrict string `json:"registered_district"`
	EventDate          string `json:"event_date"`
	RegisteredDS       string `json:"registered_ds,omitempty"`
	PersonName         string `json:"person_name,omitempty"`
	Gender             string `json:"gender,omitempty"`
	MotherName         string `json:"mother_name,omitempty"`
	MaleName           string `json:"male_name,omitempty"`
	FemaleName         string `json:"female_name,omitempty"`
	CollectionDistrict string `json:"collection_district,omitempty"`
	CollectionDS       string `json:"collection_ds,omitempty"`
	AddressLine1       string `json:"address_line1,omitempty"`
	City               string `json:"city,omitempty"`
	DeliveryDistrict   string `json:"delivery_district,omitempty"`
	DeliveryDS         string `json:"delivery_ds,omitempty"`
}

const (
	namePattern  = `^[A-Za-z]([A-Za-z ]*[A-Za-z])?$`
	nicPattern   = `^((19|20)\d{10}|\d{9}[xXvV])$`
	phonePattern = `^0\d{9}$`
)

var (
	reName  = regexp.MustCompile(namePattern)
	reNIC   = regexp.MustCompile(nicPattern)
	rePhone = regexp.MustCompile(phonePattern)
	// The portal is used in Sri Lanka: dates are compared there, not in UTC.
	colombo = time.FixedZone("+0530", 5*3600+1800)
)

// Validate checks what the schema cannot express: fields that depend on the
// certificate and delivery type, and the date. Errors name the field, never the value.
func (in Input) Validate(now time.Time) error {
	required := func(name, v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s is required", name)
		}
		return nil
	}
	latin := func(name, v string, required bool) error {
		if v == "" && !required {
			return nil
		}
		if len(v) > 200 || !reName.MatchString(v) {
			return fmt.Errorf("%s must use English letters and spaces only", name)
		}
		return nil
	}
	if !reNIC.MatchString(in.NIC) {
		return fmt.Errorf("nic is not a valid Sri Lankan NIC")
	}
	if !rePhone.MatchString(in.Phone) {
		return fmt.Errorf("phone_number must be a 10 digit Sri Lankan mobile number starting with 0")
	}
	if err := latin("requester_name", in.RequesterName, true); err != nil {
		return err
	}
	if err := required("registered_district", in.RegisteredDistrict); err != nil {
		return err
	}
	if _, err := time.Parse("2006-01-02", in.EventDate); err != nil {
		return fmt.Errorf("event_date must be YYYY-MM-DD")
	}
	if in.EventDate > now.In(colombo).Format("2006-01-02") {
		return fmt.Errorf("event_date cannot be in the future")
	}
	switch in.CertificateType {
	case "Birth", "Death":
		if err := latin("person_name", in.PersonName, true); err != nil {
			return err
		}
		if in.Gender != "Male" && in.Gender != "Female" {
			return fmt.Errorf("gender must be Male or Female")
		}
		if err := latin("mother_name", in.MotherName, false); err != nil {
			return err
		}
	case "Marriage":
		if err := latin("male_name", in.MaleName, true); err != nil {
			return err
		}
		if err := latin("female_name", in.FemaleName, true); err != nil {
			return err
		}
	default:
		return fmt.Errorf("certificate_type must be Birth, Marriage or Death")
	}
	switch in.DeliveryType {
	case "Collect":
		if err := required("collection_district", in.CollectionDistrict); err != nil {
			return err
		}
		return required("collection_ds", in.CollectionDS)
	case "Speed Post":
		for _, p := range [][2]string{{"address_line1", in.AddressLine1}, {"city", in.City}, {"delivery_district", in.DeliveryDistrict}, {"delivery_ds", in.DeliveryDS}} {
			if err := required(p[0], p[1]); err != nil {
				return err
			}
		}
		return nil
	}
	return fmt.Errorf("delivery_type must be Collect or Speed Post")
}

// MaskedPhone shows only the last four digits.
func MaskedPhone(p string) string {
	if len(p) < 4 {
		return "XXXX"
	}
	return strings.Repeat("X", len(p)-4) + p[len(p)-4:]
}
