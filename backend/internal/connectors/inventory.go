package connectors

import "gov-ai/backend/internal/connectors/contract"

// Categories are the fixed discovery categories, in display order.
var Categories = []string{
	"safety", "directory", "education", "employment", "identity", "tax", "civil-registration", "welfare",
	"elections", "police", "transport", "travel", "payments", "pensions", "finance", "utilities", "business",
	"agriculture", "open-data", "local-government",
}

// inventoryAgencies names the agencies of guidance-only services. A connector's
// own Agency() replaces its entry here.
var inventoryAgencies = []contract.Agency{
	{ID: "doenets", Name: contract.I18n{En: "Department of Examinations"}, HomeURL: "https://www.doenets.lk/"},
	{ID: "dmc", Name: contract.I18n{En: "Disaster Management Centre"}, HomeURL: "https://www.dmc.gov.lk/"},
	{ID: "govlk", Name: contract.I18n{En: "gov.lk (Government Information Centre)"}, HomeURL: "https://www.gov.lk/"},
	{ID: "moe", Name: contract.I18n{En: "Ministry of Education"}, HomeURL: "https://moe.gov.lk/en/"},
	{ID: "slbfe", Name: contract.I18n{En: "Sri Lanka Bureau of Foreign Employment"}, HomeURL: "https://www.slbfe.lk/"},
	{ID: "gn", Name: contract.I18n{En: "Ministry of Home Affairs"}, HomeURL: "http://moha.gov.lk:8090/officerinfo/"},
	{ID: "drp", Name: contract.I18n{En: "Department for Registration of Persons"}, HomeURL: "https://drp.gov.lk/"},
	{ID: "ird", Name: contract.I18n{En: "Inland Revenue Department"}, HomeURL: "https://www.ird.gov.lk/"},
	{ID: "ebmd", Name: contract.I18n{En: "Registrar General's Department"}, HomeURL: "https://online.ebmd.rgd.gov.lk/"},
	{ID: "aswesuma", Name: contract.I18n{En: "Welfare Benefits Board"}, HomeURL: "https://eservices.wbb.gov.lk/aswesuma/2025"},
	{ID: "meteo", Name: contract.I18n{En: "Department of Meteorology"}, HomeURL: "https://meteo.gov.lk/"},
	{ID: "elections", Name: contract.I18n{En: "Election Commission"}, HomeURL: "https://elections.gov.lk/"},
	{ID: "police", Name: contract.I18n{En: "Sri Lanka Police"}, HomeURL: "https://www.police.lk/"},
	{ID: "ugc", Name: contract.I18n{En: "University Grants Commission"}, HomeURL: "https://ugc.ac.lk/"},
	{ID: "etf", Name: contract.I18n{En: "Employees' Trust Fund Board"}, HomeURL: "https://www.etfb.lk/"},
	{ID: "dmt", Name: contract.I18n{En: "Department of Motor Traffic"}, HomeURL: "https://dmt.gov.lk/"},
	{ID: "immigration", Name: contract.I18n{En: "Department of Immigration and Emigration"}, HomeURL: "https://www.immigration.gov.lk/"},
	{ID: "govpay", Name: contract.I18n{En: "GovPay"}, HomeURL: "https://govpay.lk/en/"},
	{ID: "epf", Name: contract.I18n{En: "Employees' Provident Fund"}, HomeURL: "https://epf.lk/"},
	{ID: "railway", Name: contract.I18n{En: "Sri Lanka Railways"}, HomeURL: "https://railway.gov.lk/"},
	{ID: "pensions", Name: contract.I18n{En: "Department of Pensions"}, HomeURL: "https://pensions.gov.lk/"},
	{ID: "cbsl", Name: contract.I18n{En: "Central Bank of Sri Lanka"}, HomeURL: "https://www.cbsl.gov.lk/"},
	{ID: "utilities", Name: contract.I18n{En: "Ceylon Electricity Board and National Water Supply and Drainage Board"}, HomeURL: "https://www.ceb.lk/"},
	{ID: "roc", Name: contract.I18n{En: "Department of the Registrar of Companies"}, HomeURL: "https://www.drc.gov.lk/"},
	{ID: "mfa", Name: contract.I18n{En: "Ministry of Foreign Affairs (Consular Affairs)"}, HomeURL: "https://consular.mfa.gov.lk/"},
	{ID: "doa", Name: contract.I18n{En: "Department of Agriculture"}, HomeURL: "https://www.doa.gov.lk/"},
	{ID: "opendata", Name: contract.I18n{En: "data.gov.lk"}, HomeURL: "https://data.gov.lk/"},
	{ID: "localgov", Name: contract.I18n{En: "Local authorities"}, HomeURL: "https://elgservices.gov.lk/citizen/index.html"},
}

func guidance(id, agency, category string, kind contract.ServiceKind, title, summary, url string, keywords ...string) contract.Service {
	return contract.Service{
		ID: id, AgencyID: agency, Category: category, Kind: kind,
		Title: contract.I18n{En: title}, Summary: contract.I18n{En: summary},
		OfficialURL: url, Keywords: keywords,
	}
}

// inventory lists the services from the 38-service research inventory
// (work/govai-poc/research/01-gov-service-inventory.md) as guidance only. A
// connector that registers a service with the same ID replaces the entry, so the
// IDs here are the ones connectors must use.
var inventory = []contract.Service{
	// Wave 1: these get connectors during the PoC.
	guidance("dmc-warnings", "dmc", "safety", contract.KindInfo, "Disaster and weather warnings", "Current emergency warnings and situation, landslide and river-level reports.", "https://www.dmc.gov.lk/", "disaster", "flood", "landslide", "warning", "weather", "cyclone", "rain"),
	guidance("govlk-directory", "govlk", "directory", contract.KindInfo, "Government service directory", "The gov.lk service directory by category and the list of government e-services.", "https://www.gov.lk/", "directory", "e-services", "online services", "government services", "department"),
	guidance("moe-circulars", "moe", "education", contract.KindInfo, "Ministry of Education circulars and notices", "Latest circulars and notices, including Grade 1 admission circulars.", "https://moe.gov.lk/en/", "circular", "school", "grade 1", "admission", "teacher", "notice"),
	guidance("slbfe-agency-search", "slbfe", "employment", contract.KindLookup, "Licensed foreign employment agency search", "Check whether a foreign employment agency holds a valid licence.", "https://applications.slbfe.lk/feb/la/la_main.asp?&LID=1", "abroad", "foreign employment", "agency", "licence", "license", "job", "overseas", "migrant"),
	guidance("gn-finder", "gn", "identity", contract.KindLookup, "Find your Grama Niladhari officer", "Find a Grama Niladhari officer and their contact details by area.", "http://moha.gov.lk:8090/officerinfo/", "grama niladhari", "gn", "village officer", "certificate", "residence"),
	guidance("drp-nic-info", "drp", "identity", contract.KindInfo, "NIC requirements and one-day service", "Requirements, forms and one-day service rules for a National Identity Card.", "https://drp.gov.lk/en/other_service.php", "nic", "identity card", "national identity", "id card", "one-day", "photo"),
	guidance("ird-guides", "ird", "tax", contract.KindInfo, "Tax guides and filing deadlines", "Public IRD tax guides, notices and filing deadlines.", "https://www.ird.gov.lk/", "tax", "income tax", "vat", "return", "deadline", "tin", "ird"),
	guidance("ebmd-certificate-copy", "ebmd", "civil-registration", contract.KindApplication, "Certified copy of a birth, marriage or death certificate", "Request a certified copy online. An officer reviews the request, then an SMS payment link is sent.", "https://online.ebmd.rgd.gov.lk/", "birth certificate", "marriage certificate", "death certificate", "certificate copy", "registrar"),
	guidance("aswesuma-status", "aswesuma", "welfare", contract.KindStatus, "Aswesuma benefit status", "Aswesuma social registry status, annual update and appeals.", "https://eservices.wbb.gov.lk/aswesuma/2025", "aswesuma", "welfare", "benefit", "samurdhi", "subsidy", "appeal"),

	// Later waves: guidance and the official link only.
	guidance("meteo-forecasts", "meteo", "safety", contract.KindInfo, "Weather forecasts and bulletins", "District and city forecasts, warnings, marine forecasts and bulletins.", "https://meteo.gov.lk/", "weather", "forecast", "rain", "marine"),
	guidance("voter-registration", "elections", "elections", contract.KindLookup, "Check your voter registration", "Check whether you are registered to vote, by NIC, year and district.", "https://eservices.elections.gov.lk/pages/myVoterRegistration.aspx", "voter", "vote", "election", "electoral register"),
	guidance("doenets-certificates", "doenets", "education", contract.KindApplication, "O/L and A/L certificate request and result verification", "Request examination certificates or result verification online.", "https://certificate.doenets.lk/", "certificate", "result verification", "o/l certificate", "a/l certificate"),
	guidance("police-clearance-status", "police", "police", contract.KindStatus, "Police clearance status", "Check the status of a police clearance certificate application.", "https://eservices.police.lk/ClearanceCertificate/home.action", "police clearance", "clearance certificate", "character certificate"),
	guidance("police-clearance-application", "police", "police", contract.KindApplication, "Police clearance application", "Apply for a police clearance certificate.", "https://eservices.police.lk/ClearanceCertificate/home.action", "police clearance", "clearance certificate", "character certificate"),
	guidance("ugc-admissions", "ugc", "education", contract.KindInfo, "University admission cut-offs and handbook", "Z-score cut-offs, the student handbook and the application window.", "https://ugc.ac.lk/", "university", "z-score", "cut-off", "admission", "ugc"),
	guidance("etf-claims", "etf", "finance", contract.KindStatus, "ETF claim status and balance", "Employees' Trust Fund claim status and member balance.", "https://www.eservices.etfb.lk/member/loadClaimApplicationStatus", "etf", "trust fund", "claim", "balance"),
	guidance("dmt-revenue-licence", "dmt", "transport", contract.KindApplication, "Vehicle revenue licence renewal", "Renew a vehicle revenue licence online (eRL).", "https://erl1.gov.lk/services/erl/es/erl/view/index.action", "revenue licence", "vehicle licence", "erl", "vehicle"),
	guidance("dmt-appointments", "dmt", "transport", contract.KindBooking, "Motor Traffic appointments", "Book an appointment for a driving licence, vehicle registration or one-day service.", "https://dmtappointments.dmt.gov.lk/", "driving licence", "driving license", "vehicle registration", "appointment", "dmt"),
	guidance("dmt-ongoing-number", "dmt", "transport", contract.KindInfo, "Last issued vehicle number", "The last issued vehicle number by category.", "https://eservices.motortraffic.gov.lk/OngoingNo/loadHomeDmtOngoingNumber.action", "vehicle number", "number plate", "registration number"),
	guidance("passport-appointments", "immigration", "travel", contract.KindBooking, "Passport appointment booking", "Book a passport appointment.", "https://eservices.immigration.gov.lk/MakeAppointments/", "passport", "appointment", "travel document"),
	guidance("passport-application", "immigration", "travel", contract.KindApplication, "Online passport application", "Apply for a travel document online.", "https://eservices.immigration.gov.lk/onlinetd/OnlineTD/", "passport", "travel document", "renew passport"),
	guidance("dual-citizenship-visa-status", "immigration", "travel", contract.KindStatus, "Dual citizenship and visa status", "Check a dual citizenship or visa application status.", "https://eservices.immigration.gov.lk/DualCitVisaStatus/index.faces", "dual citizenship", "visa", "status"),
	guidance("govpay", "govpay", "payments", contract.KindInfo, "Pay government fees and fines", "Pay traffic fines and fees for about 700 services through a bank or fintech app.", "https://govpay.lk/en/", "fine", "traffic fine", "payment", "pay", "fee"),
	guidance("ramis", "ird", "tax", contract.KindApplication, "RAMIS: TIN registration and tax returns", "Register for a TIN, file returns and pay tax online.", "https://eservices.ird.gov.lk/Authentication/LoginEntry", "tin", "tax return", "ramis", "file tax"),
	guidance("epf-balance", "epf", "finance", contract.KindStatus, "EPF member balance", "Employees' Provident Fund member balance and statement.", "https://epf.lk/?p=1107", "epf", "provident fund", "balance", "statement"),
	guidance("railway-reservations", "railway", "transport", contract.KindBooking, "Train seat reservations and schedule", "Reserve train seats and check the schedule.", "https://seatreservation.railway.gov.lk/mtktwebslr/", "train", "railway", "seat", "reservation", "timetable"),
	guidance("slbfe-registration", "slbfe", "employment", contract.KindApplication, "Migrant worker registration and complaints", "Register as a migrant worker or file a complaint.", "https://services.slbfe.lk/main/logon", "migrant", "foreign employment", "registration", "complaint"),
	guidance("online-exam-applications", "doenets", "education", contract.KindApplication, "Online examination applications", "Apply for national examinations online.", "https://onlineexams.gov.lk/", "exam application", "apply exam"),
	guidance("pension-status", "pensions", "pensions", contract.KindStatus, "Pension status and payments", "Pension application status and payment details.", "https://pensions.gov.lk/", "pension", "retirement"),
	guidance("cbsl-exchange-rates", "cbsl", "finance", contract.KindInfo, "Exchange rates", "Official exchange rates.", "https://www.cbsl.gov.lk/", "exchange rate", "currency", "dollar"),
	guidance("utility-bills", "utilities", "utilities", contract.KindApplication, "Electricity and water bills", "Bill calculators and instant bill payment by account number.", "https://payment.ceb.lk/instantpay", "electricity", "water", "bill", "ceb", "leco"),
	guidance("company-name-search", "roc", "business", contract.KindLookup, "Company name search", "Search registered company names.", "https://eroc.drc.gov.lk/home/search", "company", "business name", "registration"),
	guidance("drp-nic-verification", "drp", "identity", contract.KindInfo, "NIC verification for institutions", "A billed NIC verification service for institutions, by agreement.", "https://drp.gov.lk/en/nicverification.php", "nic verification", "institution"),
	guidance("drp-epayments", "drp", "identity", contract.KindApplication, "NIC service payments", "Pay for NIC services online.", "https://eservices.drp.gov.lk/", "nic payment", "nic fee"),
	guidance("document-attestation", "mfa", "travel", contract.KindApplication, "Document attestation", "Consular attestation of documents, including O/L and A/L certificates.", "https://consular.mfa.gov.lk/", "attestation", "consular", "certificate", "apostille"),
	guidance("agriculture-data", "doa", "agriculture", contract.KindInfo, "Agricultural data", "Agricultural data from the Department of Agriculture.", "https://www.apiweb.doa.gov.lk/?p=4502", "agriculture", "farming", "crop"),
	guidance("open-data", "opendata", "open-data", contract.KindInfo, "Open government datasets", "Open datasets published by government bodies.", "https://data.gov.lk/", "dataset", "open data", "statistics"),
	guidance("local-taxes", "localgov", "local-government", contract.KindApplication, "Assessment tax and local authority payments", "Pay assessment tax and other local authority charges.", "https://elgservices.gov.lk/citizen/index.html", "assessment tax", "rates", "municipal", "council"),
}
