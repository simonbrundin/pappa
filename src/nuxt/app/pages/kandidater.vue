<script setup lang="ts">
/**
 * Gamla länkar till /kandidater.
 *
 * Sidan heter nu /personer, men gamla länkar (och bokmärkta
 * djuplänkar som /kandidater?person=<id>) ska fortfarande fungera.
 * Query-parameterns värden följer med i redirecten.
 */
definePageMeta({
  redirect: route => ({ path: '/personer', query: route.query }),
})
</script>

<template>
  <div />
</template>
