import React, { useState } from 'react';
import { today } from '../api';
import { useAutoRefresh } from '../navigation';
import { Banner, Chip, Result, Row, Screen, Title, useLoad } from '../ui';
import { ActivityOverview, CustomerActivity, RevenueBreakdown } from './activity';
import { reportPaths, reportPeriod, reportScopeKey } from './data';
import { ForecastSections } from './forecasts';
import { PeriodControls } from './period-controls';

const categories = [['overview', 'Genel'], ['distribution', 'Dağılım'], ['customers', 'Müşteriler'], ['forecast', 'Tahminler']];

export function Reports(props) {
  return <BusinessReports key={reportScopeKey(props.prefix, props.owner)} {...props} />;
}

function BusinessReports({ prefix, owner, message, go, dataVersion }) {
  const now = today();
  const [category, setCategory] = useState('overview');
  const [period, setPeriod] = useState(() => reportPeriod(now, 'recent'));
  const [page, setPage] = useState(1);
  const [section, setSection] = useState('intraday');
  const [day, setDay] = useState(now);
  const [days, setDays] = useState(1);
  const [horizon, setHorizon] = useState(30);

  const paths = reportPaths({ prefix, owner, category, period, page, day, days, horizon, forecastSection: section });
  const activity = useLoad(paths.activity, dataVersion);
  const segments = useLoad(paths.segments, dataVersion);
  const intraday = useLoad(paths.intraday, dataVersion);
  const business = useLoad(paths.business, dataVersion);
  const weekly = useLoad(paths.weekly, dataVersion);
  const candidates = useLoad(paths.candidates, dataVersion);
  const loads = { activity, segments, intraday, business, weekly, candidates };
  const activeLoads = Object.keys(loads).filter(key => paths[key]).map(key => loads[key]);
  useAutoRefresh(...activeLoads);

  return <Screen key={category} refresh={activeLoads}>
    <Title>{owner ? 'İşletme istatistikleri' : 'İstatistiklerim'}</Title>
    <Banner message={message} />
    <Row>{categories.map(([key, label]) => <Chip key={key} title={label} selected={category === key}
      onPress={() => setCategory(key)} />)}</Row>

    {category === 'forecast'
      ? <ForecastSections {...{ owner, section, setSection, day, setDay, days, setDays, horizon, setHorizon, loads, go }} />
      : <>
        <PeriodControls day={now} value={period} onChange={next => { setPeriod(next); setPage(1); }} />
        <Result load={activity}>{data => {
          if (category === 'overview') return <ActivityOverview data={data} />;
          if (category === 'distribution') return <RevenueBreakdown data={data} owner={owner} />;
          return <CustomerActivity data={data} segments={segments} setPage={setPage} />;
        }}</Result>
      </>}
  </Screen>;
}
