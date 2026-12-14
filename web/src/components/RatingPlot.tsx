import { useEffect, useRef } from "react";
import { Chart, LinearScale, LineController, LineElement, PointElement, Tooltip } from "chart.js";
import type { RatingPoint } from "../models";

Chart.register(LinearScale, LineController, LineElement, PointElement, Tooltip);
const dateTime = new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" });

export default function RatingPlot({ points }: { points: RatingPoint[] }) {
  const canvas = useRef<HTMLCanvasElement>(null);
  const first = points[0];
  const last = points.at(-1)!;

  useEffect(() => {
    const element = canvas.current!;
    const start = Date.parse(first.playedAt);
    const span = Date.parse(last.playedAt) - start;
    // Preserve time gaps. Use game order when the import has only one timestamp.
    const data = points.map(({ playedAt, rating }, i) => ({
      x: span ? Date.parse(playedAt) - start : i, y: rating,
    }));
    // Keep a one-point change from filling the entire chart.
    const ratings = data.map(point => point.y);
    const middle = (Math.min(...ratings) + Math.max(...ratings)) / 2;
    let chart: Chart<"line", typeof data>;
    function draw() {
      chart?.destroy();
      const style = getComputedStyle(element);
      const muted = getComputedStyle(element.parentElement!).color;
      chart = new Chart(element, {
        type: "line",
        data: { datasets: [{
          data,
          cubicInterpolationMode: "monotone",
          borderWidth: 2.5,
          borderColor: style.color,
          pointBackgroundColor: style.color,
          pointBorderWidth: 0,
          pointRadius: ({ dataIndex }) => dataIndex === points.length - 1 ? 5 : points.length <= 30 ? 3 : 0,
          pointHoverRadius: 5,
        }] },
        options: {
          animation: false,
          maintainAspectRatio: false,
          interaction: { mode: "nearest", axis: "x", intersect: false },
          scales: {
            x: { type: "linear", display: false, min: 0, max: span || points.length - 1 },
            y: {
              suggestedMin: middle - 10,
              suggestedMax: middle + 10,
              border: { display: false },
              grid: { color: style.borderTopColor, drawTicks: false },
              ticks: { color: muted, precision: 0, maxTicksLimit: 6, padding: 8, callback: value => String(value) },
            },
          },
          plugins: {
            tooltip: {
              displayColors: false,
              padding: 10,
              callbacks: {
                title: () => "",
                label: ({ dataIndex }) => {
                  const point = points[dataIndex];
                  return [String(point.rating) + " Rapid", dateTime.format(new Date(point.playedAt))];
                },
              },
            },
          },
        },
      });
    }
    draw();
    const theme = new MutationObserver(draw);
    theme.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
    const scheme = matchMedia("(prefers-color-scheme: dark)");
    scheme.addEventListener("change", draw);
    return () => {
      chart.destroy();
      theme.disconnect();
      scheme.removeEventListener("change", draw);
    };
  }, [points]);

  return <canvas ref={canvas} aria-label={`Rapid rating from ${first.rating} to ${last.rating}`} role="img" />;
}
