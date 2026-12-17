@e2e @sequential-journey @critical
Feature: Developer Portal Full-Module End-to-End User Journey & Cross-Page Consistency

  As a platform engineer using mobile, tablet, and desktop devices
  I want to sign in, navigate every module seamlessly without layout shifts, and execute real platform workflows
  So that every module functions end-to-end with verified UI and backend state.

  Scenario: Sequential authenticated journey across all 28 modules and real API flows
    Given the portal is loaded cleanly without console or page errors
    When the user signs in via the portal header
    Then the session token is stored and live authentication state is active
    When the user navigates sequentially through all 28 portal modules
    Then every module renders its unified header, status band, and workspace without horizontal overflow
    And every module header card and collapsed status card maintains identical pixel height across transitions
    When the user opens "Service catalog" and registers a unique synthetic service
    Then the new service appears in the Service Catalog UI and exists in the backend API
    When the user opens "Cluster overview" and switches across cluster tabs
    Then each cluster tab renders cleanly without crashing or overflowing
    When the user opens "Automated rollback" and verifies settings and history tabs
    Then the rollback console and status timeline operate cleanly
    When the user opens "Master data" and adds a unique synthetic dropdown entry
    Then the new master data entry persists in local storage and reloads cleanly
    When the user opens "Settings" on a live module and submits an empty required field in a create dialog
    Then validation guards prevent invalid submission without crashing
    When the user toggles dark mode and signs out
    Then protected modules display the sign-in guard cleanly
