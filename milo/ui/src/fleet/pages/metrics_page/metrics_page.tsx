import React from 'react';
import { TrackLeafRoutePageView } from '@/generic_libs/components/google_analytics';

export const PlxDashboardComponent: React.FC = () => {
    return (
      <iframe
        src="https://dashboards.corp.google.com/embed/_3520fc3f_66de_4309_bf54_cd936ceb3a78"
        height="100%"
        width="100%"
        frameBorder="0"
      />
    );
};

export function MyComponent() {
    return (
        <TrackLeafRoutePageView contentGroup="fleet-console-baseline-metrics">
            <PlxDashboardComponent />
        </TrackLeafRoutePageView>
    );
}