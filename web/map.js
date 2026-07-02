(function () {
  "use strict";

  const ALL_MODES = ["bus", "train", "tram"];
  const API = {
    groups: "/api/groups",
    vehicles: "/api/vehicles.geojson",
    stops: "/api/stops",
    zones: "/api/zones",
  };
  const REFRESH_MS = 15000;
  const STOP_SEARCH_DELAY_MS = 180;
  const DEFAULT_CENTER = [-34.9286, 138.6];
  const DEFAULT_ZOOM = 13;
  const FOCUS_ZOOM = 13.8;
  const STOP_FOCUS_ZOOM = 13.8;
  const MIN_ZOOM = 9;
  const MAX_FOCUS_ZOOM = 20;
  const MAX_CENTER_DISTANCE_KM = 150;
  const FOCUS_BOUNDS_BUFFER_KM = 20;
  const LABEL_ZOOM_THRESHOLD = 14;
  const ADELAIDE_BOUNDS = {
    minLat: -35.5,
    maxLat: -34.3,
    minLng: 138.2,
    maxLng: 139.1,
  };

  const menuToggle = document.getElementById("menu-toggle");
  const drawer = document.getElementById("filter-drawer");
  const drawerBackdrop = document.getElementById("drawer-backdrop");
  const drawerClose = document.getElementById("drawer-close");
  const groupSelect = document.getElementById("group-select");
  const routeSearch = document.getElementById("route-search");
  const routeOptions = document.getElementById("route-options");
  const routeSelectAll = document.getElementById("route-select-all");
  const routeClearAll = document.getElementById("route-clear-all");
  const stopSearch = document.getElementById("stop-search");
  const stopResults = document.getElementById("stop-results");
  const stopSelection = document.getElementById("stop-selection");
  const stopSelectionLabel = document.getElementById("stop-selection-label");
  const stopClear = document.getElementById("stop-clear");
  const modeSelectAll = document.getElementById("mode-select-all");
  const modeButtons = Array.from(document.querySelectorAll(".chip[data-mode]"));

  const params = new URLSearchParams(window.location.search);
  const initialGroup = params.get("group") || "all";
  const initialRoute = (params.get("route") || "all").split(",").filter(Boolean);
  const initialMode = parseModeParam(params.get("mode"));
  const initialRequestedFocus = parseFocusParams(params);
  const initialExternalGeoloc = parseExternalGeoloc(params);
  const initialView = resolveInitialView(initialExternalGeoloc, initialRequestedFocus);
  const initialBounds = buildViewBounds(initialView.center);

  groupSelect.value = initialGroup;

  const darkMedia = window.matchMedia("(prefers-color-scheme: dark)");
  const map = L.map("map", {
    zoomControl: false,
    preferCanvas: true,
    minZoom: MIN_ZOOM,
    zoomSnap: 0.1,
    zoomDelta: 1,
  }).setView(initialView.center, initialView.zoom);
  L.control.zoom({ position: "topright" }).addTo(map);

  let tileLayer = null;
  let markersLayer = L.layerGroup().addTo(map);
  let zonesLayer = L.layerGroup().addTo(map);
  let latestCollection = null;
  let latestGroups = [];
  let latestZones = [];
  let latestOutlierCount = 0;
  let refreshTimer = null;
  let stopSearchTimer = null;
  let routeCatalog = [];
  let selectedModes = new Set(initialMode);
  let selectedRoutes = new Set(initialRoute.includes("all") ? [] : initialRoute);
  let selectedStop = null;
  let locationButton = null;
  let userLocationMarker = null;
  let userLocationAccuracy = null;
  let userLocationWatchId = null;
  let isLocating = false;
  let followLocation = false;
  let programmaticMoveUntil = 0;
  let currentConstraintBounds = initialBounds;

  function parseModeParam(value) {
    if (!value || value === "none") {
      return [];
    }
    if (value === "all") {
      return [...ALL_MODES];
    }
    return value.split(",").filter((mode) => ALL_MODES.includes(mode));
  }

  function parseFocusZoomParam(value) {
    if (value === null || value === "") {
      return FOCUS_ZOOM;
    }
    const zoom = Number(value);
    return Number.isFinite(zoom) ? Math.max(MIN_ZOOM, Math.min(MAX_FOCUS_ZOOM, zoom)) : FOCUS_ZOOM;
  }

  function buildBoundsForCenter(centerLat, centerLng, radiusKm) {
    const latDelta = radiusKm / 111.32;
    const lngScale = Math.max(0.2, Math.cos(centerLat * Math.PI / 180));
    const lngDelta = radiusKm / (111.32 * lngScale);

    return L.latLngBounds(
      [centerLat - latDelta, centerLng - lngDelta],
      [centerLat + latDelta, centerLng + lngDelta]
    );
  }

  function buildDefaultBounds() {
    return buildBoundsForCenter(DEFAULT_CENTER[0], DEFAULT_CENTER[1], MAX_CENTER_DISTANCE_KM);
  }

  function buildViewBounds(center) {
    const bounds = buildDefaultBounds();
    const focusBounds = buildBoundsForCenter(center[0], center[1], FOCUS_BOUNDS_BUFFER_KM);
    bounds.extend(focusBounds.getSouthWest());
    bounds.extend(focusBounds.getNorthEast());
    return bounds;
  }

  function setMapBoundsForCenter(lat, lng) {
    currentConstraintBounds = buildViewBounds([lat, lng]);
  }

  function enforceCurrentBounds() {
    if (!currentConstraintBounds || currentConstraintBounds.contains(map.getCenter())) {
      return;
    }
    programmaticMoveUntil = Date.now() + 800;
    map.panInsideBounds(currentConstraintBounds, { animate: false });
  }

  function parseFocusParams(searchParams) {
    const rawLatitude = searchParams.get("focus_lat");
    const rawLongitude = searchParams.get("focus_lng");
    if (rawLatitude === null || rawLatitude === "" || rawLongitude === null || rawLongitude === "") {
      return null;
    }
    const latitude = Number(rawLatitude);
    const longitude = Number(rawLongitude);
    if (!Number.isFinite(latitude) || !Number.isFinite(longitude)) {
      return null;
    }
    return {
      latitude,
      longitude,
      zoom: parseFocusZoomParam(searchParams.get("focus_zoom")),
    };
  }

  function parseExternalGeoloc(searchParams) {
    const raw = searchParams.get("geoloc");
    if (!raw) {
      return null;
    }

    const parts = raw.split(",").map((part) => Number(part.trim()));
    if (parts.length < 2 || !Number.isFinite(parts[0]) || !Number.isFinite(parts[1])) {
      return null;
    }

    return {
      latitude: parts[0],
      longitude: parts[1],
      accuracy: Number.isFinite(parts[2]) ? Math.max(0, parts[2]) : 0,
      zoom: parseFocusZoomParam(searchParams.get("focus_zoom")),
    };
  }

  function resolveInitialView(externalGeoloc, requestedFocus) {
    if (externalGeoloc) {
      return {
        center: [externalGeoloc.latitude, externalGeoloc.longitude],
        zoom: externalGeoloc.zoom,
      };
    }

    if (requestedFocus) {
      return {
        center: [requestedFocus.latitude, requestedFocus.longitude],
        zoom: requestedFocus.zoom,
      };
    }

    return {
      center: DEFAULT_CENTER,
      zoom: DEFAULT_ZOOM,
    };
  }

  function updateUrl() {
    const next = new URL(window.location.href);
    next.searchParams.set("group", groupSelect.value);
    next.searchParams.set("route", selectedRoutes.size === 0 ? "all" : Array.from(selectedRoutes).sort().join(","));

    if (selectedModes.size === 0) {
      next.searchParams.set("mode", "none");
    } else if (selectedModes.size === ALL_MODES.length) {
      next.searchParams.set("mode", "all");
    } else {
      next.searchParams.set("mode", Array.from(selectedModes).sort().join(","));
    }

    window.history.replaceState({}, "", next);
  }

  function updateLocationButtonState(state) {
    if (!locationButton) {
      return;
    }

    locationButton.classList.toggle("is-active", state === "active");
    locationButton.classList.toggle("is-loading", state === "loading");
    locationButton.classList.toggle("is-error", state === "error");
    locationButton.setAttribute("aria-busy", state === "loading" ? "true" : "false");
  }

  function ensureUserLocationLayers() {
    if (!userLocationAccuracy) {
      userLocationAccuracy = L.circle([0, 0], {
        radius: 0,
        stroke: false,
        fillColor: "#38bdf8",
        fillOpacity: 0.18,
      }).addTo(map);
    }

    if (!userLocationMarker) {
      userLocationMarker = L.marker([0, 0], {
        interactive: false,
        icon: L.divIcon({
          className: "user-location-shell",
          html: '<div class="user-location-dot"></div>',
          iconSize: [18, 18],
          iconAnchor: [9, 9],
        }),
      }).addTo(map);
    }
  }

  function applyFocus(lat, lng, zoom, fly) {
    const nextZoom = Math.max(MIN_ZOOM, Math.min(MAX_FOCUS_ZOOM, zoom));
    setMapBoundsForCenter(lat, lng);
    programmaticMoveUntil = Date.now() + 1500;
    if (fly) {
      map.flyTo([lat, lng], nextZoom, { duration: 0.6 });
      return;
    }
    map.setView([lat, lng], nextZoom);
  }

  function applyInitialView() {
    applyFocus(initialView.center[0], initialView.center[1], initialView.zoom, false);
  }

  function stabilizeInitialView() {
    map.invalidateSize(false);
    applyInitialView();
  }

  function updateUserLocation(position, options = {}) {
    const latitude = position?.coords?.latitude;
    const longitude = position?.coords?.longitude;
    const accuracy = position?.coords?.accuracy;

    if (!Number.isFinite(latitude) || !Number.isFinite(longitude)) {
      return;
    }

    ensureUserLocationLayers();
    userLocationMarker.setLatLng([latitude, longitude]);
    userLocationAccuracy.setLatLng([latitude, longitude]);
    userLocationAccuracy.setRadius(Number.isFinite(accuracy) ? accuracy : 0);
    updateLocationButtonState("active");
    isLocating = false;

    if (options.recenter) {
      applyFocus(latitude, longitude, FOCUS_ZOOM, true);
      return;
    }

    if (followLocation) {
      setMapBoundsForCenter(latitude, longitude);
      programmaticMoveUntil = Date.now() + 1200;
      map.panTo([latitude, longitude], { animate: true, duration: 0.45 });
    }
  }

  function applyExternalGeoloc(geoloc) {
    if (!geoloc) {
      return;
    }

    ensureUserLocationLayers();
    userLocationMarker.setLatLng([geoloc.latitude, geoloc.longitude]);
    userLocationAccuracy.setLatLng([geoloc.latitude, geoloc.longitude]);
    userLocationAccuracy.setRadius(geoloc.accuracy);
    updateLocationButtonState("active");
  }

  function handleLocationError(error) {
    isLocating = false;
    updateLocationButtonState("error");
  }

  function startLocationTracking(options = {}) {
    if (!navigator.geolocation || isLocating) {
      return;
    }

    isLocating = true;
    followLocation = true;
    updateLocationButtonState("loading");

    navigator.geolocation.getCurrentPosition(
      (position) => {
        updateUserLocation(position, { recenter: true });

        if (userLocationWatchId === null) {
          userLocationWatchId = navigator.geolocation.watchPosition(
            (watchPosition) => {
              updateUserLocation(watchPosition, { recenter: false });
            },
            (watchError) => {
              console.warn("Transit map location watch failed", watchError);
              if (watchError?.code === 1) {
                followLocation = false;
                updateLocationButtonState("error");
              }
            },
            {
              enableHighAccuracy: false,
              maximumAge: 60000,
              timeout: 20000,
            }
          );
        }
      },
      (error) => {
        console.warn("Transit map location request failed", error);
        if (options.autoRequested) {
          followLocation = false;
        }
        handleLocationError(error);
      },
      {
        enableHighAccuracy: true,
        maximumAge: options.autoRequested ? 60000 : 0,
        timeout: 10000,
      }
    );
  }

  function requestAutomaticLocationFocus() {
    if (!navigator.geolocation || !navigator.permissions) {
      return;
    }

    navigator.permissions.query({ name: "geolocation" }).then((result) => {
      if (result.state === "granted") {
        startLocationTracking({ autoRequested: true });
      }
    }).catch((error) => {
      console.warn("Transit map permissions query failed", error);
    });
  }

  function createLocationControl() {
    const LocationControl = L.Control.extend({
      options: {
        position: "topright",
      },
      onAdd() {
        const container = L.DomUtil.create("div", "leaflet-bar leaflet-control location-control");
        const button = L.DomUtil.create("button", "location-button", container);
        button.type = "button";
        button.innerHTML = '<i class="mdi mdi-crosshairs-gps"></i>';
        button.setAttribute("aria-label", "Show my location");
        button.title = "Show my location";

        L.DomEvent.disableClickPropagation(container);
        L.DomEvent.on(button, "click", (event) => {
          L.DomEvent.stop(event);
          startLocationTracking({ autoRequested: false });
        });

        locationButton = button;
        updateLocationButtonState("idle");
        return container;
      },
    });

    map.addControl(new LocationControl());
  }

  function resolvedTheme() {
    return darkMedia.matches ? "dark" : "light";
  }

  function applyTheme() {
    const theme = resolvedTheme();
    document.body.classList.toggle("theme-dark", theme === "dark");

    const tileUrl = theme === "dark"
      ? "https://{s}.basemaps.cartocdn.com/dark_all/{z}/{x}/{y}{r}.png"
      : "https://{s}.basemaps.cartocdn.com/light_all/{z}/{x}/{y}{r}.png";

    if (tileLayer) {
      map.removeLayer(tileLayer);
    }

    tileLayer = L.tileLayer(tileUrl, {
      attribution: "&copy; OpenStreetMap contributors &copy; CARTO",
      subdomains: "abcd",
      maxZoom: 20,
    }).addTo(map);
  }

  function updateModeButtons() {
    for (const button of modeButtons) {
      const mode = button.dataset.mode;
      const active = selectedModes.has(mode);
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", active ? "true" : "false");
    }
  }

  function updateStopSelectionUI() {
    if (!selectedStop) {
      stopSelection.hidden = true;
      stopSelectionLabel.textContent = "";
      return;
    }
    stopSelection.hidden = false;
    stopSelectionLabel.textContent = `${selectedStop.name} · ${selectedStop.route_ids.length} routes`;
  }

  function hasValidStopLocation(stop) {
    return stop && Number.isFinite(stop.latitude) && Number.isFinite(stop.longitude);
  }

  function focusSelectedStop() {
    if (!hasValidStopLocation(selectedStop)) {
      return;
    }

    followLocation = false;
    applyFocus(selectedStop.latitude, selectedStop.longitude, STOP_FOCUS_ZOOM, true);
  }

  function clearSelectedStop(clearRoutes, refreshCatalog = true) {
    selectedStop = null;
    updateStopSelectionUI();
    stopResults.hidden = true;
    stopResults.innerHTML = "";
    if (clearRoutes) {
      selectedRoutes.clear();
    }
    if (refreshCatalog && latestCollection) {
      repopulateRoutes(latestCollection);
    } else if (clearRoutes) {
      renderRouteOptions();
    }
  }

  function currentModeSet() {
    return selectedModes.size === ALL_MODES.length ? null : new Set(selectedModes);
  }

  function findGroup(groupID) {
    return latestGroups.find((group) => group.id === groupID) || null;
  }

  function matchesRouteToken(token, routeID) {
    if (token === routeID) {
      return true;
    }
    if (!routeID.startsWith(token) || routeID.length <= token.length) {
      return false;
    }
    return /^[A-Z0-9/]+$/.test(routeID.slice(token.length));
  }

  function routeMatchesGroup(routeID, routeMode, groupID) {
    if (!groupID || groupID === "all") {
      return true;
    }

    const group = findGroup(groupID);
    if (!group) {
      return false;
    }

    for (const mode of group.modes || []) {
      if (mode === routeMode) {
        return true;
      }
    }

    for (const token of group.route_ids || []) {
      if (matchesRouteToken(token, routeID)) {
        return true;
      }
    }

    return false;
  }

  function markerClass(directionId) {
    if (directionId === 0) {
      return "bus-marker direction-0";
    }
    if (directionId === 1) {
      return "bus-marker direction-1";
    }
    return "bus-marker direction-unknown";
  }

  function filterCollection(collection) {
    const activeRoutes = selectedRoutes.size > 0 ? new Set(selectedRoutes) : null;
    const activeModes = currentModeSet();
    let outlierCount = 0;

    const features = (collection.features || []).filter((feature) => {
      const properties = feature.properties || {};
      const routeId = properties.route_id || "";
      const routeMode = properties.route_mode || "";
      const coordinates = feature?.geometry?.coordinates;

      if (!Array.isArray(coordinates) || coordinates.length < 2) {
        outlierCount += 1;
        return false;
      }

      const lng = Number(coordinates[0]);
      const lat = Number(coordinates[1]);
      if (
        lat < ADELAIDE_BOUNDS.minLat ||
        lat > ADELAIDE_BOUNDS.maxLat ||
        lng < ADELAIDE_BOUNDS.minLng ||
        lng > ADELAIDE_BOUNDS.maxLng
      ) {
        outlierCount += 1;
        return false;
      }

      if (activeRoutes && !activeRoutes.has(routeId)) {
        return false;
      }
      if (!activeRoutes && !routeMatchesGroup(routeId, routeMode, groupSelect.value)) {
        return false;
      }
      if (activeModes !== null && !activeModes.has(routeMode)) {
        return false;
      }
      return true;
    });

    return {
      type: "FeatureCollection",
      features,
      outlierCount,
    };
  }

  function render(collection) {
    markersLayer.clearLayers();

    const filtered = filterCollection(collection);
    latestOutlierCount = filtered.outlierCount || 0;
    const showLabels = map.getZoom() >= LABEL_ZOOM_THRESHOLD;

    for (const feature of filtered.features) {
      const coordinates = feature?.geometry?.coordinates;
      if (!Array.isArray(coordinates) || coordinates.length < 2) {
        continue;
      }

      const properties = feature.properties || {};
      const routeId = properties.route_id || "?";
      const directionId = properties.direction_id;
      const lat = coordinates[1];
      const lng = coordinates[0];

      const marker = L.marker([lat, lng], {
        icon: L.divIcon({
          className: "bus-marker-shell",
          html: `<div class="${markerClass(directionId)}${showLabels ? "" : " compact"}">${showLabels ? routeId : ""}</div>`,
          iconSize: showLabels ? [40, 40] : [18, 18],
          iconAnchor: showLabels ? [20, 36] : [9, 18],
        }),
      });

      marker.bindPopup(
        `<strong>Route ${escapeHtml(routeId)}</strong>` +
          `<div>Vehicle ${escapeHtml(properties.vehicle_label || properties.vehicle_id || "unknown")}</div>` +
          `<div>Trip ${escapeHtml(properties.trip_id || "unknown")}</div>`
      );
      marker.addTo(markersLayer);
    }
  }

  function renderZones(zones) {
    zonesLayer.clearLayers();
    latestZones = zones || [];

    for (const zone of latestZones) {
      if (!Array.isArray(zone.polygon) || zone.polygon.length < 4) {
        continue;
      }
      const latLngs = zone.polygon.map((point) => [point[1], point[0]]);
      const polygon = L.polygon(latLngs, {
        color: "#0ea5e9",
        weight: 1.5,
        opacity: 0.75,
        fillColor: "#38bdf8",
        fillOpacity: 0.08,
        interactive: false,
      });
      polygon.bindPopup(`<strong>${escapeHtml(zone.name || zone.id)}</strong>`);
      polygon.addTo(zonesLayer);
    }
  }

  function renderGroupOptions() {
    const current = groupSelect.value;
    groupSelect.innerHTML = "";

    const allOption = document.createElement("option");
    allOption.value = "all";
    allOption.textContent = "All route sets";
    groupSelect.appendChild(allOption);

    for (const group of latestGroups) {
      const option = document.createElement("option");
      option.value = group.id;
      option.textContent = group.name;
      groupSelect.appendChild(option);
    }

    groupSelect.value = latestGroups.some((group) => group.id === current) ? current : "all";
  }

  function repopulateRoutes(collection) {
    const activeModes = currentModeSet();

    if (selectedStop) {
      routeCatalog = Array.from(new Set(selectedStop.route_ids || []))
        .filter((routeID) => {
          const routeMode = selectedStop.route_modes?.[routeID];
          return activeModes === null || !routeMode || activeModes.has(routeMode);
        })
        .sort((left, right) => left.localeCompare(right, undefined, { numeric: true }));
      renderRouteOptions();
      return;
    }

    const available = new Set();
    for (const feature of collection.features || []) {
      const routeId = feature?.properties?.route_id;
      const routeMode = feature?.properties?.route_mode;
      if (!routeId) {
        continue;
      }
      if (!routeMatchesGroup(routeId, routeMode, groupSelect.value)) {
        continue;
      }
      if (activeModes !== null && !activeModes.has(routeMode)) {
        continue;
      }
      available.add(routeId);
    }

    for (const routeId of selectedRoutes) {
      available.add(routeId);
    }

    routeCatalog = Array.from(available).sort((left, right) => left.localeCompare(right, undefined, { numeric: true }));
    renderRouteOptions();
  }

  function renderRouteOptions() {
    const query = routeSearch.value.trim().toLowerCase();
    routeOptions.innerHTML = "";

    for (const routeId of routeCatalog) {
      if (query && !routeId.toLowerCase().includes(query)) {
        continue;
      }

      const label = document.createElement("label");
      label.className = "route-option";

      const checkbox = document.createElement("input");
      checkbox.type = "checkbox";
      checkbox.value = routeId;
      checkbox.checked = selectedRoutes.has(routeId);
      checkbox.addEventListener("change", () => {
        clearSelectedStop(false);
        if (checkbox.checked) {
          selectedRoutes.add(routeId);
        } else {
          selectedRoutes.delete(routeId);
        }
        updateUrl();
        render(latestCollection);
      });

      const text = document.createElement("span");
      text.textContent = routeId;

      label.appendChild(checkbox);
      label.appendChild(text);
      routeOptions.appendChild(label);
    }
  }

  function renderStopResults(stops) {
    stopResults.innerHTML = "";
    if (!stops.length) {
      stopResults.hidden = true;
      return;
    }

    for (const stop of stops) {
      const item = document.createElement("button");
      item.type = "button";
      item.className = "search-result";
      item.innerHTML = `<div><strong>${escapeHtml(stop.name || stop.id)}</strong><small>${escapeHtml((stop.route_ids || []).join(", "))}</small></div>`;
      item.addEventListener("click", () => {
        selectedStop = stop;
        selectedRoutes = new Set(stop.route_ids || []);
        groupSelect.value = "all";
        stopSearch.value = stop.name || stop.id || "";
        stopResults.hidden = true;
        updateStopSelectionUI();
        repopulateRoutes(latestCollection || { features: [] });
        updateUrl();
        focusSelectedStop();
        if (latestCollection) {
          render(latestCollection);
        }
      });
      stopResults.appendChild(item);
    }

    stopResults.hidden = false;
  }

  async function searchStops() {
    const query = stopSearch.value.trim();
    if (query.length < 2) {
      stopResults.hidden = true;
      stopResults.innerHTML = "";
      return;
    }

    const url = new URL(API.stops, window.location.origin);
    url.searchParams.set("q", query);
    url.searchParams.set("limit", "8");
    const response = await fetch(url, { cache: "no-store" });
    if (!response.ok) {
      throw new Error(`HTTP ${response.status}`);
    }

    const payload = await response.json();
    const stops = (payload.stops || []).map((stop) => {
      const routeModes = {};
      for (const routeID of stop.route_ids || []) {
        const route = (latestCollection?.features || []).find((feature) => feature?.properties?.route_id === routeID);
        if (route?.properties?.route_mode) {
          routeModes[routeID] = route.properties.route_mode;
        }
      }
      return { ...stop, route_modes: routeModes };
    });
    renderStopResults(stops);
  }

  async function loadAndRender() {
    try {
      const [vehicleResponse, groupsResponse, zoneResponse] = await Promise.all([
        fetch(API.vehicles, { cache: "no-store" }),
        fetch(API.groups, { cache: "no-store" }),
        fetch(API.zones, { cache: "no-store" }),
      ]);
      for (const response of [vehicleResponse, groupsResponse, zoneResponse]) {
        if (!response.ok) {
          throw new Error(`HTTP ${response.status}`);
        }
      }

      const collection = await vehicleResponse.json();
      const groupsPayload = await groupsResponse.json();
      const zonesPayload = await zoneResponse.json();

      latestCollection = collection;
      latestGroups = groupsPayload.groups || [];
      renderGroupOptions();
      renderZones(zonesPayload.zones || []);
      repopulateRoutes(collection);
      render(collection);
      updateUrl();
    } catch (error) {
      console.error("Transit map refresh failed", error);
    }
  }

  function handleFilterChange() {
    if (!latestCollection) {
      return;
    }
    repopulateRoutes(latestCollection);
    updateUrl();
    render(latestCollection);
  }

  function openDrawer() {
    document.body.classList.add("drawer-open");
    menuToggle.setAttribute("aria-expanded", "true");
    drawer.setAttribute("aria-hidden", "false");
    drawerBackdrop.hidden = false;
  }

  function closeDrawer() {
    document.body.classList.remove("drawer-open");
    menuToggle.setAttribute("aria-expanded", "false");
    drawer.setAttribute("aria-hidden", "true");
    drawerBackdrop.hidden = true;
  }

  function escapeHtml(value) {
    return String(value)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll("\"", "&quot;")
      .replaceAll("'", "&#39;");
  }

  menuToggle.addEventListener("click", openDrawer);
  drawerClose.addEventListener("click", closeDrawer);
  drawerBackdrop.addEventListener("click", closeDrawer);

  groupSelect.addEventListener("change", () => {
    if (selectedStop) {
      clearSelectedStop(true);
    }
    handleFilterChange();
  });

  modeSelectAll.addEventListener("click", () => {
    selectedModes = new Set(ALL_MODES);
    updateModeButtons();
    handleFilterChange();
  });

  for (const button of modeButtons) {
    button.addEventListener("click", () => {
      const mode = button.dataset.mode;
      if (selectedModes.has(mode)) {
        selectedModes.delete(mode);
      } else {
        selectedModes.add(mode);
      }
      updateModeButtons();
      handleFilterChange();
    });
  }

  routeSearch.addEventListener("input", renderRouteOptions);

  routeSelectAll.addEventListener("click", () => {
    clearSelectedStop(false);
    selectedRoutes = new Set(routeCatalog);
    renderRouteOptions();
    updateUrl();
    if (latestCollection) {
      render(latestCollection);
    }
  });

  routeClearAll.addEventListener("click", () => {
    clearSelectedStop(false);
    selectedRoutes.clear();
    renderRouteOptions();
    updateUrl();
    if (latestCollection) {
      render(latestCollection);
    }
  });

  stopSearch.addEventListener("input", () => {
    clearTimeout(stopSearchTimer);
    if (!stopSearch.value.trim()) {
      clearSelectedStop(false);
      return;
    }
    stopSearchTimer = window.setTimeout(async () => {
      try {
        await searchStops();
      } catch (error) {
        console.error("Stop search failed", error);
      }
    }, STOP_SEARCH_DELAY_MS);
  });

  stopClear.addEventListener("click", () => {
    stopSearch.value = "";
    clearSelectedStop(true);
    updateUrl();
    if (latestCollection) {
      render(latestCollection);
    }
  });

  darkMedia.addEventListener("change", applyTheme);
  document.addEventListener("visibilitychange", () => {
    if (!document.hidden) {
      loadAndRender();
    }
  });

  map.on("dragstart", () => {
    if (Date.now() >= programmaticMoveUntil) {
      followLocation = false;
    }
  });
  map.on("zoomstart", () => {
    if (Date.now() >= programmaticMoveUntil) {
      followLocation = false;
    }
  });
  map.on("zoomend", () => {
    enforceCurrentBounds();
    if (latestCollection) {
      render(latestCollection);
    }
  });
  map.on("moveend", enforceCurrentBounds);

  updateModeButtons();
  updateStopSelectionUI();
  applyTheme();
  applyInitialView();
  window.setTimeout(stabilizeInitialView, 0);
  createLocationControl();
  applyExternalGeoloc(initialExternalGeoloc);
  requestAutomaticLocationFocus();
  loadAndRender();
  refreshTimer = window.setInterval(loadAndRender, REFRESH_MS);

  window.addEventListener("beforeunload", () => {
    if (refreshTimer) {
      window.clearInterval(refreshTimer);
    }
    if (userLocationWatchId !== null && navigator.geolocation) {
      navigator.geolocation.clearWatch(userLocationWatchId);
    }
  });
  window.addEventListener("load", stabilizeInitialView, { once: true });
})();
