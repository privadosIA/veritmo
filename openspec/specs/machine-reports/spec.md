# machine-reports Specification

## Purpose
Gives people a public place to report how Veritmo behaves on their machine. It also has the public README show the hardware tiers, so someone can tell what to expect from their own machine.

## Requirements

### Requirement: Machine reports have a public place to go

The public repository SHALL have an issue form for machine reports, and every place where Veritmo asks for one — the experimental tier's invitation in `veritmo machine`, `/api/machine` and the setup, and the benchmark's export — SHALL give its address. Veritmo SHALL never send a report by itself.

#### Scenario: AMD user tries Vulkan
- **WHEN** `veritmo machine` shows a tier marked experimental
- **THEN** the line under it gives the address of the machine-report form

#### Scenario: Benchmark finished
- **WHEN** the setup benchmark has a report ready
- **THEN** a "Send this report" button opens the form in the browser and the person attaches the file; nothing is uploaded by the page

### Requirement: The public README shows the tiers

The public README SHALL hold the tiers table generated from the capability table, refreshed by the public sync, which SHALL fail when the public README lacks the markers.

