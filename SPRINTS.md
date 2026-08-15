# Taifa Care — Engineering Roadmap & Sprints Plan

> **Project:** Taifa Care (`github.com/quinton-8/project`)  
> **Target Market:** Kisumu & surrounding regions, Kenya  
> **Core Focus:** Pediatric care accessibility, queue congestion relief, smart routing & transport scheduling  
> **Created:** 2026-08-15  
> **Status:** Active Roadmap  

---

## 📌 Sprint Overview & Dependency Graph

```
[Sprint 0: Stability & Safety] ──► [Sprint 1: Database Persistence] ──► [Sprint 2: Provider & Patient Onboarding]
                                                                                       │
┌──────────────────────────────────────────────────────────────────────────────────────┴────────────────┐
▼                                                                                                       ▼
[Sprint 3: Dynamic Queue & Waitlists]                                                    [Sprint 4: Production SMS Gateway]
│                                                                                                       │
└──────────────────────────────────────────────────┬────────────────────────────────────────────────────┘
                                                   ▼
                                  [Sprint 5: M-Pesa & Health Cards]
                                                   │
                                                   ▼
                                  [Sprint 6: Auth, Security & RBAC]
                                                   │
                                                   ▼
                                  [Sprint 7: Mobile/Web UI & QR Codes]
```

---

## 🚀 Sprint 0: Immediate Stability, Concurrency Safety & Core Testing
**Objective:** Fix existing runtime vulnerabilities, eliminate fatal panic risks in Go maps, standardize data models, and set up automated unit testing.

- [x] **Task 0.1: Concurrency-Safe DataStore (`internal/database/db.go`)**
  - Add `sync.RWMutex` to `DataStore` to protect all read/write operations against Go runtime fatal race crashes (`fatal error: concurrent map read and map write`).
  - Wrap `GetAvailableDoctors`, `CreateAppointment`, `GetAppointment`, and `UpdateAppointment` with proper `RLock()` and `Lock()`.
- [x] **Task 0.2: Standardize Struct JSON Tags (`internal/models/models.go`)**
  - Standardize JSON tags across `Doctor`, `Client`, `Appointment`, and `Hospital` (consistent snake_case).
  - Add missing tags for `models.Client` and `models.Doctor` (e.g. `is_contractual`, `is_enrolled`, `available_time`).
- [x] **Task 0.3: Robust Error & Boundary Handling in AI Handler (`internal/handlers/handlers.go`)**
  - Validate query parameters (`lat`, `lng`, `preference`) with proper error responses.
  - Guard against empty Gemini AI candidate responses (`resp.Candidates` / `Parts` boundary checks) to prevent nil-pointer panics.
  - Add a fallback mechanism if `GEMINI_API_KEY` is not configured.
- [x] **Task 0.4: Fix Dockerfile Cache Layer (`Dockerfile`)**
  - Uncomment `COPY go.sum ./` to enable reliable, reproducible Docker builds.
- [x] **Task 0.5: Automated Unit & Handler Tests (`internal/...`)**
  - Write unit tests for `haversineDistance` calculation and travel time estimation.
  - Write test cases for `SmartMatchDoctors` categorization (Quickest Available, Top Rated Overall, Top Rated Independents).
  - Test `ConfirmAppointment` reminder time window calculations.

---

## 🗄️ Sprint 1: Persistent Storage & Data Layer Architecture
**Objective:** Transition from in-memory Go maps to a production relational database (PostgreSQL / SQLite).

- [ ] **Task 1.1: Database Engine & Migration Framework Setup**
  - Integrate SQL database driver (e.g., `pgx` / PostgreSQL or modern SQLite) with migration tooling (`golang-migrate` or `pressly/goose`).
- [ ] **Task 1.2: Relational Schema Design**
  - Tables:
    - `hospitals` (id, name, lat, lng, contact_phone, city)
    - `doctors` (id, name, specialty, hospital_id, is_contractual, city, is_enrolled, lat, lng, current_queue, avg_consult_time, rating)
    - `doctor_schedules` (id, doctor_id, start_time, end_time, is_booked)
    - `clients` (id, phone_number, name, saved_lat, saved_lng, registered_at)
    - `appointments` (id, doctor_id, client_id, scheduled_time, needs_transport, pickup_point, transport_cost, status, departure_time, reminder_time, reminder_sent)
- [ ] **Task 1.3: Repository Pattern Implementation**
  - Define `DoctorRepository`, `AppointmentRepository`, and `HospitalRepository` interfaces to decouple business logic from storage.
- [ ] **Task 1.4: Database Seeding & Integration Testing**
  - Seed initial Kisumu hospitals (Aga Khan Kisumu, JOOTRH, Milimani) and doctors into migrations.

---

## 🏥 Sprint 2: Provider Onboarding, Pharmacies & Patient Registry
**Objective:** Implement endpoints to register doctors, pharmacies, clinics, and patients per the Kisumu rollout plan.

- [ ] **Task 2.1: Doctor & Clinic Enrollment API**
  - `POST /api/v1/doctors/enroll` — Register new independent or contractual pediatricians.
  - `PUT /api/v1/doctors/{id}/availability` — Manage available consultation slots.
  - `PUT /api/v1/doctors/{id}/profile` — Update clinic location coordinates, specialty, and contact details.
- [ ] **Task 2.2: Pharmacy Registration API**
  - `POST /api/v1/pharmacies` — Register local partner pharmacies in Kisumu for prescription referrals.
  - `GET /api/v1/pharmacies/nearest` — Find nearest pharmacy by patient geolocation.
- [ ] **Task 2.3: Patient / Parent Registration & Saved Pickup Points**
  - `POST /api/v1/clients/register` — Onboard parents/guardians with phone number and child details.
  - `PUT /api/v1/clients/{id}/pickup-points` — Save frequently used pickup points (e.g., estate gates, schools).

---

## ⏱️ Sprint 3: Dynamic Queue Management & Cancellation Spot Reallocation
**Objective:** Enable real-time clinic congestion tracking, walk-in management, and automated spot reassignments.

- [ ] **Task 3.1: Live Queue Updates & Walk-In Patient Valuation**
  - `PATCH /api/v1/doctors/{id}/queue` — Allow doctor/receptionist to increment/decrement live queue count.
  - `POST /api/v1/doctors/{id}/walk-in` — Register walk-in patients and dynamically recalculate next available appointment slots.
- [ ] **Task 3.2: Real-Time Congestion & Waiting Index API**
  - `GET /api/v1/doctors/{id}/congestion` — Return real-time estimated wait time and congestion score.
  - `GET /api/v1/hospitals/{id}/congestion` — Aggregate clinic queue metrics for facility overview.
- [ ] **Task 3.3: Waitlist & Cancellation Cascade Engine**
  - When an appointment is marked `cancelled` in `CancelAppointment`:
    - Automatically check if there are pending waitlisted clients for that doctor.
    - Reserve the newly freed slot for the next incoming patient and trigger an instant SMS notification.

---

## 📲 Sprint 4: Production SMS Gateway & Reliable Worker Job
**Objective:** Replace console placeholder logs with live telecom SMS integration (Africa's Talking / Twilio).

- [ ] **Task 4.1: Africa's Talking / Twilio SMS Provider Client**
  - Implement SMS sender service supporting local Kenyan phone formats (`+254...`).
  - Configure SMS templates for:
    - Booking confirmations
    - Departure time countdown reminders ("Time to leave for Dr. X at Y clinic")
    - Spot opening alerts for waitlisted patients
- [ ] **Task 4.2: Resilient Background Worker (`internal/worker/worker.go`)**
  - Update `StartReminderJob` with database query locking (prevent duplicate SMS on parallel worker instances).
  - Add exponential backoff and retry handling for failed SMS dispatches.
  - Implement graceful shutdown with context cancellation (`context.Context`).

---

## 💳 Sprint 5: M-Pesa Daraja Payments, Transport Logistics & Health Cards
**Objective:** Enable transport booking fee payments, M-Pesa STK push, and health card / insurance verification.

- [ ] **Task 5.1: M-Pesa Daraja API Integration**
  - Implement STK Push (`POST /api/v1/payments/stkpush`) for instant mobile money checkout of transport cost or checkup booking deposits.
  - Implement M-Pesa callback webhook (`POST /api/v1/payments/callback`) to verify and confirm transaction receipts.
- [ ] **Task 5.2: Health Card & Insurance Verification Flow**
  - Support NHIF / SHA / Private Insurance card details capture in booking payload.
  - Add logic to allow free/discounted initial checkups to establish patient-doctor agreements.
- [ ] **Task 5.3: Transport Dispatch & Confirmation Webhook**
  - If `needs_transport` is true, trigger transport request (partner driver or local cab dispatch).
  - Provide departure time acknowledgement endpoint.

---

## 🔒 Sprint 6: Authentication, Authorization & Security
**Objective:** Secure all patient data and clinical records according to Kenya Data Protection Act (DPA 2019).

- [ ] **Task 6.1: Phone OTP / Passwordless Authentication**
  - `POST /api/v1/auth/request-otp` & `POST /api/v1/auth/verify-otp` for seamless mobile login.
  - JWT token issuance with role claims (`patient`, `doctor`, `admin`).
- [ ] **Task 6.2: Role-Based Access Control (RBAC) Middleware**
  - Protect doctor-only endpoints (queue updates, schedule changes) and admin-only endpoints.
- [ ] **Task 6.3: Rate Limiting & API Hardening**
  - Apply IP/User rate limiting on SMS trigger endpoints to prevent SMS flooding costs.
  - Audit sensitive patient data encryption at rest and in transit.

---

## 📱 Sprint 7: Frontend Applications & Physical QR Code Marketing
**Objective:** Build client interfaces and marketing QR entry points per `method.txt`.

- [ ] **Task 7.1: Patient Web / Mobile App (PWA or Mobile)**
  - Interactive map view of Kisumu showing nearby pediatricians with congestion tags (Green/Amber/Red).
  - AI Assistant chat modal ("Recommend a doctor near Milimani with shortest wait time").
  - 1-click booking, transport selection, and M-Pesa checkout.
- [ ] **Task 7.2: Doctor / Receptionist Fast Dashboard**
  - Simple counter UI for clinic assistants to click `+1` / `-1` on the patient waiting room.
- [ ] **Task 7.3: Dynamic QR Code Generator for School & Hospital Posters**
  - Generate trackable QR codes linked to specific school campaigns or hospital poster locations.
  - Onboard parents scanning posters directly into the nearest pediatrician booking flow.
