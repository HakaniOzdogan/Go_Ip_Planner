<script setup lang="ts">
import { computed } from 'vue'
import { geoNaturalEarth1, geoPath, type GeoProjection } from 'd3-geo'
import { feature } from 'topojson-client'
import type { Topology, GeometryObject } from 'topojson-specification'
import type { FeatureCollection, Geometry } from 'geojson'
import { CircleCheck, CircleX, MapPin } from '@lucide/vue'
import landTopology from 'world-atlas/land-110m.json'
import type { DnsMapPin } from '../types/dnsCheck'

const props = defineProps<{ servers: DnsMapPin[] }>()

const width = 720
const height = 360

// world-atlas ships pre-simplified TopoJSON so this stays a small (~55KB)
// static import rather than pulling a full vector map or hitting a tile
// service — topojson-client turns its arc-encoded land object back into
// plain GeoJSON polygons that d3-geo can project and render as SVG paths.
const landGeometry = (landTopology as unknown as Topology).objects.land as GeometryObject
const landFeatures = feature(landTopology as unknown as Topology, landGeometry) as unknown as FeatureCollection<Geometry>

const projection: GeoProjection = geoNaturalEarth1().fitSize([width, height], landFeatures)
const pathGenerator = geoPath(projection)
const landPath = pathGenerator(landFeatures) || ''

type Pin = { key: string; x: number; y: number; server: DnsMapPin }

const pins = computed<Pin[]>(() => {
  const placed: Pin[] = []
  for (const server of props.servers) {
    const projected = projection([server.lon, server.lat])
    if (!projected) continue
    placed.push({ key: server.server, x: projected[0], y: projected[1], server })
  }
  return placed
})

function statusClass(status: string | undefined): 'ok' | 'bad' | 'pending' {
  if (status === 'resolved') return 'ok'
  if (status === 'notFound' || status === 'error') return 'bad'
  return 'pending'
}
</script>

<template>
  <div class="dns-map-wrap">
    <svg :viewBox="`0 0 ${width} ${height}`" class="dns-map-svg" role="img" aria-label="DNS resolver locations on a world map">
      <path :d="landPath" class="dns-map-land" />
      <g v-for="pin in pins" :key="pin.key" class="dns-map-pin-group">
        <circle :cx="pin.x" :cy="pin.y" r="4.5" class="dns-map-pin" :class="statusClass(pin.server.status)" />
        <title>{{ pin.server.provider }} — {{ pin.server.location }}{{ pin.server.status ? ` (${pin.server.status})` : '' }}</title>
      </g>
    </svg>
    <div class="dns-map-legend">
      <span class="dns-map-legend-item"><MapPin :size="14" class="dns-map-legend-pin" /> Server Location</span>
      <span class="dns-map-legend-item ok"><CircleCheck :size="14" /> Resolved</span>
      <span class="dns-map-legend-item bad"><CircleX :size="14" /> Not Resolved</span>
    </div>
  </div>
</template>
