<template>
    <div :id="id" ref="LineChartRef" :style="{ height: height, width: width }" />
</template>
<script lang="ts" setup>
import { onMounted, nextTick, watch, onBeforeUnmount, ref } from 'vue';
import echarts from '@/utils/echarts';
import { useGlobalStore } from '@/composables/useGlobalStore';
import { computeSizeFromKBs, computeSizeFromKB, computeSizeFromMB } from '@/utils/size';
import { hexToRgba, loadChartPalette } from '@/utils/market-theme';
import i18n from '@/lang';
const { themeConfig } = useGlobalStore();
const isDarkTheme = ref(false);
const LineChartRef = ref<HTMLElement>();
let mediaQuery: MediaQueryList;
let resizeObserver: ResizeObserver | undefined;
let themeObserver: MutationObserver | undefined;
let themeFrame: number | undefined;
const props = defineProps({
    id: {
        type: String,
        default: 'lineChartId',
    },
    width: {
        type: String,
        default: '100%',
    },
    height: {
        type: String,
        default: '200px',
    },
    dataZoom: {
        type: Boolean,
        default: false,
    },
    renderer: {
        type: String,
        default: undefined,
    },
    option: {
        type: Object,
        required: true,
    },
});

// Series colors follow the active market theme (ginkgo / red). Each line
// gets a solid stroke plus a soft top-down fade of the same hue, so
// overlapping areas stay readable instead of stacking opaque blocks.
const loadSeriesStyle = (index: number, total: number) => {
    const palette = loadChartPalette();
    const color = palette[index % palette.length];
    const alpha = total > 1 ? 0.16 : 0.28;
    return {
        itemStyle: { color },
        lineStyle: { width: 1.6, color },
        areaStyle: {
            color: new echarts.graphic.LinearGradient(0, 0, 0, 1, [
                { offset: 0, color: hexToRgba(color, alpha) },
                { offset: 1, color: hexToRgba(color, 0.01) },
            ]),
        },
    };
};

function initChart() {
    const chartDom = LineChartRef.value;
    if (!chartDom) {
        return;
    }
    if (themeConfig.value.theme === 'auto') {
        isDarkTheme.value = window.matchMedia('(prefers-color-scheme: dark)').matches;
    } else {
        isDarkTheme.value = themeConfig.value.theme === 'dark';
    }
    let itemChart = echarts?.getInstanceByDom(chartDom);
    const optionItem = itemChart?.getOption();
    const itemSelect = Array.isArray(optionItem?.legend) ? optionItem?.legend?.[0] : optionItem?.legend;
    if (itemChart == null) {
        const initOptions = props.renderer ? { renderer: props.renderer as 'canvas' | 'svg' } : undefined;
        itemChart = echarts.init(chartDom, undefined, initOptions);
    }
    const style = getComputedStyle(document.documentElement);
    const primaryTextColor = style.getPropertyValue('--el-text-color-primary').trim() || '#303133';
    const regularTextColor = style.getPropertyValue('--el-text-color-regular').trim() || '#606266';
    const secondaryTextColor = style.getPropertyValue('--el-text-color-secondary').trim() || '#909399';
    const borderColor = style.getPropertyValue('--el-border-color-light').trim() || '#e4e7ed';
    const tooltipBackgroundColor = style.getPropertyValue('--el-bg-color-overlay').trim() || '#ffffff';

    const series = [];
    if (props.option?.yData?.length) {
        const total = props.option.yData.length;
        props.option?.yData.forEach((item: any, index: number) => {
            const style = loadSeriesStyle(index, total);
            series.push({
                name: item?.name,
                type: 'line',
                smooth: true,
                itemStyle: item.itemStyle ?? style.itemStyle,
                lineStyle: item.lineStyle ?? (item.itemStyle ? undefined : style.lineStyle),
                areaStyle: item.areaStyle ?? style.areaStyle,
                data: item?.data,
                showSymbol: item.showSymbol ?? false,
                symbolSize: item.symbolSize,
                sampling: 'lttb',
                yAxisIndex: item.yAxisIndex ? 1 : null,
            });
        });
    }
    const yAxis = [];
    if (props.option.yAxis && props.option.yAxis.length > 0) {
        props.option.yAxis.forEach((item: any) => {
            yAxis.push({
                ...item,
                splitLine: {
                    ...item.splitLine,
                    show: true,
                    lineStyle: {
                        ...item.splitLine?.lineStyle,
                        type: 'dashed',
                        opacity: isDarkTheme.value ? 0.1 : 1,
                        color: borderColor,
                    },
                },
                axisLabel: {
                    color: secondaryTextColor,
                    ...item.axisLabel,
                },
                nameTextStyle: {
                    color: secondaryTextColor,
                    ...item.nameTextStyle,
                },
            });
        });
    }

    const grid = props.option.grid || { left: '7%', right: '7%', bottom: '20%' };
    const defaultTooltip = {
        trigger: 'axis',
        formatter: function (datas: any) {
            let res = echarts.format.encodeHTML(datas[0].name) + '<br/>';
            switch (props.option.formatStr) {
                case 'KB/s':
                    for (const item of datas) {
                        res +=
                            item.marker +
                            ' ' +
                            echarts.format.encodeHTML(item.seriesName) +
                            i18n.global.t('commons.colon') +
                            echarts.format.encodeHTML(computeSizeFromKBs(item.data)) +
                            '<br/>';
                    }
                    break;
                case 'KB':
                    for (const item of datas) {
                        res +=
                            item.marker +
                            ' ' +
                            echarts.format.encodeHTML(item.seriesName) +
                            i18n.global.t('commons.colon') +
                            echarts.format.encodeHTML(computeSizeFromKB(item.data)) +
                            '<br/>';
                    }
                    break;
                case 'MB':
                    for (const item of datas) {
                        res +=
                            item.marker +
                            ' ' +
                            echarts.format.encodeHTML(item.seriesName) +
                            i18n.global.t('commons.colon') +
                            echarts.format.encodeHTML(computeSizeFromMB(item.data)) +
                            '<br/>';
                    }
                    break;
                default:
                    for (const item of datas) {
                        res +=
                            item.marker +
                            ' ' +
                            echarts.format.encodeHTML(item.seriesName) +
                            i18n.global.t('commons.colon') +
                            echarts.format.encodeHTML(item.data) +
                            echarts.format.encodeHTML(props.option.formatStr) +
                            '<br/>';
                    }
                    break;
            }
            return res;
        },
    };
    const tooltip = props.option.tooltip || defaultTooltip;
    const option = {
        animation: (props.option.xData?.length ?? 0) <= 3000,
        title: [
            {
                left: props.option.titleLeft ?? 'center',
                text: props.option.title,
                show: props.option.title,
                textStyle: {
                    color: primaryTextColor,
                    fontWeight: 500,
                },
            },
        ],
        zlevel: 1,
        z: 1,
        tooltip: {
            appendToBody: true,
            backgroundColor: tooltipBackgroundColor,
            borderColor,
            textStyle: {
                color: regularTextColor,
            },
            ...tooltip,
            extraCssText: `${tooltip.extraCssText || ''}; z-index: 3000;`,
        },
        grid,
        legend: {
            ...itemSelect,
            right: grid.right || 10,
            itemWidth: 8,
            icon: 'circle',
            ...props.option.legend,
            selected: { ...props.option.legend?.selected, ...itemSelect?.selected },
            textStyle: {
                ...itemSelect?.textStyle,
                ...props.option.legend?.textStyle,
                color: regularTextColor,
            },
        },
        xAxis: {
            ...props.option.xAxis,
            data: props.option.xData,
            boundaryGap: false,
            axisLabel: {
                ...props.option.xAxis?.axisLabel,
                color: secondaryTextColor,
            },
            axisLine: {
                ...props.option.xAxis?.axisLine,
                lineStyle: {
                    ...props.option.xAxis?.axisLine?.lineStyle,
                    color: borderColor,
                },
            },
            axisTick: {
                ...props.option.xAxis?.axisTick,
                lineStyle: {
                    ...props.option.xAxis?.axisTick?.lineStyle,
                    color: borderColor,
                },
            },
        },
        yAxis: props.option.yAxis
            ? yAxis
            : {
                  name: '( ' + props.option.formatStr + ' )',
                  nameTextStyle: {
                      color: secondaryTextColor,
                  },
                  axisLabel: {
                      color: secondaryTextColor,
                  },
                  splitLine: {
                      //分隔辅助线
                      lineStyle: {
                          type: 'dashed', //线的类型 虚线0
                          opacity: isDarkTheme.value ? 0.1 : 1, //透明度
                          color: borderColor,
                      },
                  },
              },
        series: series,
        dataZoom: [
            {
                ...((props.option.xAxis?.min ?? props.option.xData?.[0]) != null
                    ? { startValue: props.option.xAxis?.min ?? props.option.xData[0] }
                    : {}),
                left: grid.left,
                right: grid.right,
                show: props.dataZoom,
            },
        ],
    };
    // 渲染数据
    itemChart.setOption(option, true);
}

function changeChartSize() {
    const chartDom = LineChartRef.value;
    if (!chartDom) {
        return;
    }
    echarts.getInstanceByDom(chartDom)?.resize();
}

watch(
    () => props.option,
    (val) => {
        if (val) {
            nextTick(() => {
                initChart();
            });
        }
    },
);

// The root style attribute changes many times while a theme is applied;
// coalesce them into one re-render per frame.
function handleThemeChange() {
    if (themeFrame !== undefined) return;
    themeFrame = requestAnimationFrame(() => {
        themeFrame = undefined;
        initChart();
    });
}

onMounted(() => {
    nextTick(() => {
        mediaQuery = window.matchMedia('(prefers-color-scheme: dark)');
        mediaQuery.addEventListener('change', handleThemeChange);
        // The market theme is applied asynchronously after the page loads,
        // re-render once the root palette changes.
        themeObserver = new MutationObserver(handleThemeChange);
        themeObserver.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'style'] });
        initChart();
        window.addEventListener('resize', changeChartSize);
        if (LineChartRef.value) {
            resizeObserver = new ResizeObserver(changeChartSize);
            resizeObserver.observe(LineChartRef.value);
        }
    });
});

onBeforeUnmount(() => {
    if (themeFrame !== undefined) cancelAnimationFrame(themeFrame);
    if (LineChartRef.value) {
        echarts.getInstanceByDom(LineChartRef.value)?.dispose();
    }
    window.removeEventListener('resize', changeChartSize);
    mediaQuery?.removeEventListener('change', handleThemeChange);
    themeObserver?.disconnect();
    resizeObserver?.disconnect();
});
</script>
<style lang="scss" scoped></style>
