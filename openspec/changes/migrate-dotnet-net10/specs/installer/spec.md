# installer

## ADDED Requirements

### Requirement: The .NET services run on a supported runtime without a runtime installed

Every .NET service SHALL target a .NET version under Microsoft's support (net10.0 at this change) and SHALL be published self-contained, so that
running it needs no .NET runtime on the machine; the .NET SDK SHALL be required only to build them.

#### Scenario: A machine without .NET
- **WHEN** the components release's services are installed on a machine with no .NET runtime
- **THEN** each service starts and answers its health check

#### Scenario: Building from source
- **WHEN** `scripts/install.sh --build` runs on a machine without the .NET 10 SDK
- **THEN** it offers `dotnet-sdk-10.0` (or Arch's `dotnet-sdk`) and no longer asks for the ASP.NET Core runtime
