# BAS Platform — Integrator Experience & Business Case

## The Problem We're Solving

Building automation integrators run their business in two modes:

1. **Project mode** — programming and commissioning new installs. This is how they win contracts and bill hours. Speed, reliability, and tooling quality directly affect their project margin.

2. **Service mode** — managing a portfolio of live buildings under service contracts. This is recurring revenue. The quality of their remote monitoring and response capability determines how many sites one technician can manage, and therefore how profitable their service business is.

Today, Niagara is the dominant platform for both. It is powerful but carries serious friction:
- Expensive per-device licensing that integrators must pass through to clients
- Java-based desktop tooling that feels dated and requires on-site access
- No modern cloud management layer — multi-site visibility requires third-party bolt-ons
- High barrier to entry for new integrators (certification cost, tooling complexity)
- No ecosystem for extending the platform — integrators are locked into what Tridium ships

The platform replaces Niagara with a modern, web-native alternative that is faster to program, cheaper to deploy, and cloud-connected from day one.

---

## The Three Layers

### Layer 1 — Onsite Runtime

**What it is:**
The Go binary deployed on a Windows VM at the client site. This is the core BAS engine — wire sheet execution, BACnet IP I/O, local point management, scheduling, alarming, and historical logging. It runs continuously as a Windows service and operates fully offline. The permanent license model means a site never goes dark due to billing.

**Who cares:** The integrator programming and commissioning the site.

**Their day-to-day with it:**
- Open a browser, navigate to the local instance UI
- Discover BACnet devices on the network, browse points
- Build control logic visually on the wire sheet — drag, connect, wire
- Configure schedules, alarms, setpoints
- Commission: go live, watch real data flow, tune logic
- Hand off to the building owner with a live running system

**The Niagara comparison:**
Niagara requires installing the Workbench desktop app, connecting via a proprietary protocol, and working in a Java UI that hasn't meaningfully changed in a decade. Our wire sheet runs in a browser, works remotely over any network, and saves without a proprietary file format.

**Key integrator benefits:**
- No per-device or per-point licensing — one flat subscription covers all their sites
- Browser-based tooling — commission from the office, the truck, or the client lobby
- Faster wire sheet — modern React-based UI with real-time data flowing through nodes
- No certification gatekeeping — any competent integrator can onboard without a training course

**Revenue impact for integrators:**
- Lower licensing pass-through cost = more competitive bids or better margin
- Faster commissioning = more projects per year with the same team
- Browser-based remote access = fewer truck rolls during commissioning

---

### Layer 2 — Cloud Services

**What it is:**
A cloud platform that connects all of an integrator's deployed instances into a single management layer. Subscription-based, per integrator, unlimited instances. This is what transforms a solo practitioner or small firm into a scalable service business.

**Who cares:** The integrator managing a portfolio of live sites under service contracts.

**Their day-to-day with it:**
- Log into the cloud console from anywhere
- See all sites at a glance — online/offline status, active alarms, last-seen
- Drill into any site remotely without VPN or on-site visit
- Receive alarm notifications (email, SMS, push) across all sites in one feed
- View trending data and historical logs for any point on any site
- Provision new instances for new projects from the console
- Manage the instance lifecycle — transfer sites when contracts change hands

**Cloud service capabilities (MVP and near-term roadmap):**

| Capability | Value to Integrator |
|------------|-------------------|
| Multi-site dashboard | See entire portfolio in one view |
| Remote instance access | Diagnose and fix issues without a truck roll |
| Centralized alarm feed | Single pane of glass for all site alarms |
| Alarm notifications | Email/SMS/push so nothing slips through |
| Instance provisioning | Spin up new sites in minutes |
| Instance transfer | Hand off sites cleanly when contracts change |
| Software update delivery | Push updates to all instances from console |
| Historical data sync | Long-term trending stored in cloud, not just local |

**The service contract math:**

A typical integrator service contract covers 1-2 site visits per year plus emergency response. The real margin killer is truck rolls — sending a technician to site for something that could have been diagnosed remotely.

With cloud remote access and centralized alarming, one technician can realistically manage 3-4x more sites under service contract. That's the business case:

| Scenario | Without Cloud Services | With Cloud Services |
|----------|----------------------|-------------------|
| Sites per technician | 15-20 | 50-60 |
| Truck rolls per site/year | 3-4 | 1-2 |
| Service contract margin | Thin | Strong |
| Emergency response time | Hours (travel) | Minutes (remote) |

**Subscription positioning:**
The subscription is not a software rental — it's the infrastructure that makes their service business scalable. Frame it as: *"What would you pay to double your service contract capacity without hiring another technician?"*

Suggested pricing anchor: **$200-300/month per integrator**, unlimited instances. At 20 service sites billing $150-300/month each, the subscription cost is less than 5% of their service revenue.

---

### Layer 3 — Premium App Marketplace

**What it is:**
A developer ecosystem built on top of the cloud platform. Third-party developers publish apps that extend cloud services with vertical-specific analytics, integrations, and automation. Integrators and building owners subscribe to apps through the marketplace. The platform takes a revenue share.

**Who cares:** Integrators looking to offer differentiated services, building owners wanting outcomes beyond basic control, developers with BAS domain expertise.

**The flywheel:**
More integrators on the platform → more buildings generating data → more valuable dataset for analytics developers → better apps → more differentiated services for integrators → more integrators on the platform.

**App categories (illustrative):**

*Analytics & Optimization*
- Fault detection and diagnostics (FDD) — automatically identify equipment problems before failure
- Energy benchmarking — compare building performance against similar facilities
- HVAC optimization — ML-driven setpoint optimization for efficiency

*Integrations*
- Work order system connectors (ServiceTrade, FieldEdge, ServiceTitan)
- Utility API integrations — real-time energy pricing, demand response signals
- Tenant notification systems

*Vertical Packages*
- Healthcare — compliance reporting, critical environment monitoring
- Data centers — PUE tracking, cooling optimization
- Retail chains — multi-location standardized reporting and benchmarking
- Education — occupancy-based control, utility reporting

*Integrator Tools*
- Automated commissioning reports
- As-built documentation generators
- Client-facing building dashboards (white-labeled)

**Business model:**

| Participant | Revenue Model |
|-------------|--------------|
| Platform | 30% revenue share on all marketplace transactions |
| App developer | 70% of subscription revenue, access to building data APIs |
| Integrator | Resells or recommends apps to clients, earns margin |
| Building owner | Pays for apps that deliver measurable outcomes |

**Why developers will build here:**
- Access to a deployed base of real buildings with live data
- Standardized data APIs — no custom integration per customer
- Built-in billing and distribution
- Growing customer base without a sales team

**Why integrators will use it:**
- Differentiate their service offering beyond basic controls
- Offer outcomes (energy savings, predictive maintenance) not just uptime
- New revenue stream: app resale margin or white-labeled client dashboards

---

## The Integrator Journey (Full Arc)

```
Discovery
  Integrator hears about the platform from a peer or finds it online
  Sees "no per-device licensing, browser-based wire sheet"
  Signs up for a free trial

First Project
  Downloads installer, deploys on a Windows VM at a test site or their office
  Connects to a BACnet device, browses points
  Builds a simple wire sheet — AHU control or a VAV sequence
  Commissions it, watches it work
  "This is actually faster than Niagara"

Subscription Conversion
  Wants to deploy at a real client site
  Subscribes — $200-300/month
  Provisions first production instance from the console
  Delivers the project, bills the client

Portfolio Growth
  Lands more projects, provisions more instances
  Starts using the cloud console for multi-site visibility
  First time they fix an alarm remotely without a truck roll — this is the aha moment
  Starts building service contracts around remote monitoring capability

Marketplace Adoption
  Integrator's client asks about energy reporting
  They find an energy benchmarking app in the marketplace
  Add it to the client's site, mark it up 20%, bill it monthly
  First time the platform earns them money they didn't have to work for

Advocacy
  Integrator recommends the platform to a peer
  "I run 40 sites and my subscription costs less than one truck roll"
  Becomes an evangelist — this is your growth engine
```

---

## Competitive Positioning Summary

| Dimension | Niagara | This Platform |
|-----------|---------|--------------|
| Licensing model | Per-device, $800-1500/JACE | Per-integrator flat subscription |
| Tooling | Java desktop (Workbench) | Browser-based, any device |
| Remote access | VPN or Niagara Supervisor | Built-in cloud tunnel |
| Multi-site management | Requires Supervisor license | Included in subscription |
| Ecosystem | Closed, Tridium-controlled | Open marketplace |
| Entry barrier | High (certification, cost) | Low (sign up, download, deploy) |
| Offline operation | Yes | Yes (permanent local license) |

---

## MVP Success Metrics

For the initial tester cohort (target: 10-20 integrators), success looks like:

- **Activation:** Integrator completes first wire sheet and connects to a real BACnet device within their first session
- **Conversion:** Integrator deploys at a real client site (not just a test bench)
- **Retention:** Integrator provisions a second instance within 60 days
- **Advocacy:** At least 1 in 5 integrators refers another integrator unprompted
- **Service adoption:** At least half of subscribed integrators use the cloud console for remote monitoring within 90 days

The single most important signal in early testing: **does the integrator feel faster than they do in Niagara?** If yes, you have a product. If no, the wire sheet UX needs work before anything else.

---

## What Is Out of Scope for MVP

- Marketplace (Layer 3) — build the integrator base first
- Modbus, MQTT protocol drivers — BACnet IP covers most commercial HVAC work
- Building owner direct accounts — sell through integrators initially
- Mobile app — browser responsive is sufficient for MVP
- White-label offering — post-MVP for larger integrator firms
- Billing automation (Stripe) — manual subscription management is fine for first 20 customers
